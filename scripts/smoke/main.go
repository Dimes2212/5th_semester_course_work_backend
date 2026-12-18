// Command smoke exercises an isolated CampusLost deployment with disposable accounts.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type client struct {
	base string
	http *http.Client
}

type item struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

func main() {
	baseURL := flag.String("url", "http://127.0.0.1:8080", "URL of a disposable deployment")
	proxy := flag.Bool("proxy", false, "test behind a temporary HTTPS reverse proxy")
	flag.Parse()
	client := client{base: strings.TrimRight(*baseURL, "/"), http: &http.Client{Timeout: 75 * time.Second}}
	if *proxy {
		target, err := url.Parse(client.base)
		check(err)
		server := httptest.NewTLSServer(httputil.NewSingleHostReverseProxy(target))
		defer server.Close()
		client.base = server.URL
		client.http = server.Client()
		client.http.Timeout = 75 * time.Second
	}

	check(client.run())
}

func (c client) run() error {
	if err := c.call("GET", "/health", "", "", nil, 200, nil); err != nil {
		return err
	}
	var documents struct {
		ConsentVersion string `json:"consent_version"`
	}
	if err := c.call("GET", "/api/v1/legal", "", "", nil, 200, &documents); err != nil {
		return err
	}
	var categories, locations []struct{ ID int }
	if err := c.call("GET", "/api/v1/categories", "", "", nil, 200, &categories); err != nil {
		return err
	}
	if err := c.call("GET", "/api/v1/locations", "", "", nil, 200, &locations); err != nil {
		return err
	}
	if len(categories) == 0 || len(locations) == 0 {
		return fmt.Errorf("lookup data is empty")
	}

	author, err := c.register("author", documents.ConsentVersion)
	if err != nil {
		return err
	}
	participant, err := c.register("participant", documents.ConsentVersion)
	if err != nil {
		return err
	}
	outsider, err := c.register("outsider", documents.ConsentVersion)
	if err != nil {
		return err
	}
	if err := c.call("GET", "/api/v1/admin/users", outsider, "", nil, 403, nil); err != nil {
		return err
	}

	var listing item
	err = c.postJSON("/api/v1/listings", author, map[string]any{
		"title": "Deployment smoke " + rand.Text(), "description": "Temporary fixture",
		"category_id": categories[0].ID, "location_id": locations[0].ID, "kind": "found",
		"event_at": time.Now().UTC(),
	}, 201, &listing)
	if err != nil {
		return err
	}
	listingPath := "/api/v1/listings/" + listing.ID
	if err := c.call("DELETE", listingPath, outsider, "", nil, 404, nil); err != nil {
		return err
	}
	var feed struct{ Items []item }
	if err := c.call("GET", "/api/v1/listings", "", "", nil, 200, &feed); err != nil {
		return err
	}
	if len(feed.Items) == 0 || feed.Items[0].ID != listing.ID {
		return fmt.Errorf("new listing missing from feed")
	}

	if err := c.checkPhoto(author, outsider, listingPath); err != nil {
		return err
	}
	var conversation item
	if err := c.call("POST", listingPath+"/conversations", participant, "", nil, 200, &conversation); err != nil {
		return err
	}
	messages := "/api/v1/conversations/" + conversation.ID + "/messages"
	if err := c.call("GET", messages, outsider, "", nil, 404, nil); err != nil {
		return err
	}
	if err := c.checkChat(author, participant, messages); err != nil {
		return err
	}
	log.Println("Smoke passed: health, auth, role/ownership checks, lookups, feed, S3 upload/read/delete and chat WebSocket.")
	return nil
}

func (c client) register(role, consentVersion string) (string, error) {
	email := "smoke-" + strings.ToLower(rand.Text()) + "@example.com"
	password := rand.Text()
	var response struct {
		Tokens struct {
			Access string `json:"access_token"`
		}
	}
	err := c.postJSON("/api/v1/auth/register", "", map[string]string{
		"full_name": "Smoke " + role, "email": email,
		"password": password, "password_confirmation": password,
		"consent_version": consentVersion,
	}, 201, nil)
	if err != nil {
		return "", err
	}
	err = c.postJSON("/api/v1/auth/login", "", map[string]string{
		"email": email, "password": password,
	}, 200, &response)
	return response.Tokens.Access, err
}

func (c client) checkPhoto(author, outsider, listing string) error {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("photo", "smoke.png")
	if err != nil {
		return err
	}
	if err := png.Encode(part, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	contentType := writer.FormDataContentType()
	if err := c.call("POST", listing+"/photos", outsider, contentType, bytes.NewReader(body.Bytes()), 404, nil); err != nil {
		return err
	}
	var photo item
	if err := c.call("POST", listing+"/photos", author, contentType, &body, 201, &photo); err != nil {
		return err
	}
	readErr := signedPhotoStatus(photo.URL, 200)
	if err := c.call("DELETE", listing+"/photos/"+photo.ID, author, "", nil, 204, nil); err != nil {
		return err
	}
	if readErr != nil {
		return readErr
	}
	return signedPhotoStatus(photo.URL, 404)
}

func signedPhotoStatus(rawURL string, want int) error {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "https" {
		return fmt.Errorf("expected an HTTPS presigned photo URL")
	}
	client := &http.Client{Timeout: 15 * time.Second}
	response, err := client.Get(rawURL)
	if err != nil {
		return fmt.Errorf("could not read signed photo URL")
	}
	defer response.Body.Close()
	if response.StatusCode != want {
		return fmt.Errorf("signed photo returned %d, expected %d", response.StatusCode, want)
	}
	return nil
}

func (c client) checkChat(author, participant, messages string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	header := http.Header{"Authorization": {"Bearer " + author}}
	wsURL := "ws" + strings.TrimPrefix(c.base, "http") + "/api/v1/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPClient: c.http, HTTPHeader: header})
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	const message = "Deployment smoke message"
	if err := c.postJSON(messages, participant, map[string]string{"text": message}, 201, nil); err != nil {
		return err
	}
	var event struct {
		Type string
		Data struct{ Text string }
	}
	if err := wsjson.Read(ctx, conn, &event); err != nil {
		return err
	}
	if event.Type != "message_created" || event.Data.Text != message {
		return fmt.Errorf("unexpected WebSocket message")
	}
	return c.call("GET", messages, author, "", nil, 200, nil)
}

func (c client) postJSON(path, token string, data any, status int, out any) error {
	body, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return c.call("POST", path, token, "application/json", bytes.NewReader(body), status, out)
}

func (c client) call(method, path, token, contentType string, body io.Reader, want int, out any) error {
	request, err := http.NewRequest(method, c.base+path, body)
	if err != nil {
		return err
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != want {
		return fmt.Errorf("%s %s returned %d, expected %d", method, path, response.StatusCode, want)
	}
	if out != nil {
		return json.NewDecoder(response.Body).Decode(out)
	}
	_, err = io.Copy(io.Discard, response.Body)
	return err
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
