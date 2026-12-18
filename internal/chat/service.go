package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Dimes2212/5th_semester_course_work_backend/internal/realtime"
	"github.com/jackc/pgx/v5"
)

type EventPublisher interface {
	Publish(userID string, event realtime.Event)
}

type Service struct {
	repository *Repository
	publisher  EventPublisher
}

func (s *Service) GetSafety(ctx context.Context, conversationID, userID string) (Safety, error) {
	if !isValidUUID(conversationID) {
		return Safety{}, ErrConversationNotFound
	}
	safety, err := s.repository.GetSafety(ctx, conversationID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Safety{}, ErrConversationNotFound
	}
	return safety, err
}

func (s *Service) SetBlock(ctx context.Context, conversationID, userID string, blocked bool) (Safety, error) {
	if !isValidUUID(conversationID) {
		return Safety{}, ErrConversationNotFound
	}
	safety, err := s.repository.SetBlock(ctx, conversationID, userID, blocked)
	if errors.Is(err, pgx.ErrNoRows) {
		return Safety{}, ErrConversationNotFound
	}
	return safety, err
}

func (s *Service) ReportConversation(ctx context.Context, conversationID, userID string, messageID *string, reason string) error {
	if !isValidUUID(conversationID) {
		return ErrConversationNotFound
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || strings.ContainsRune(reason, 0) || utf8.RuneCountInString(reason) > 500 ||
		(messageID != nil && !isValidUUID(*messageID)) {
		return ErrInvalidReport
	}

	err := s.repository.CreateReport(ctx, conversationID, userID, messageID, reason)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrConversationNotFound
	}
	return err
}

func NewService(repository *Repository, publisher EventPublisher) *Service {
	return &Service{
		repository: repository,
		publisher:  publisher,
	}
}

func (s *Service) CreateOrGetConversation(ctx context.Context, listingID string, initiatorID string) (Conversation, error) {
	if !isValidUUID(listingID) {
		return Conversation{}, ErrInvalidListingID
	}

	currentConversation, err := s.repository.CreateOrGetConversation(ctx, listingID, initiatorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Conversation{}, ErrConversationUnavailable
	}

	if errors.Is(err, ErrConversationUnavailable) ||
		errors.Is(err, ErrCannotStartConversationWithSelf) {
		return Conversation{}, err
	}

	if err != nil {
		return Conversation{}, fmt.Errorf(
			"create or get conversation: %w",
			err,
		)
	}

	return currentConversation, nil
}

func (s *Service) GetConversationsByUserID(ctx context.Context, userID string) ([]Conversation, error) {
	conversations, err := s.repository.FindConversationsByUserID(
		ctx,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"find conversations by user id: %w",
			err,
		)
	}

	return conversations, nil
}

func (s *Service) GetMessagesByConversationID(ctx context.Context, conversationID string, userID string) ([]Message, error) {
	ok := isValidUUID(conversationID)
	if !ok {
		return []Message{}, ErrInvalidConversationID
	}

	messages, err := s.repository.FindMessagesByConversationID(ctx, conversationID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConversationNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("find conversation messages: %w", err)
	}

	return messages, nil
}

func (s *Service) CreateMessage(ctx context.Context, conversationID string, senderID string, text string) (Message, error) {
	if !isValidUUID(conversationID) {
		return Message{}, ErrInvalidConversationID
	}

	text, err := normalizeMessageText(text)
	if err != nil {
		return Message{}, err
	}

	message, recipientID, err := s.repository.CreateMessage(ctx, conversationID, senderID, text)
	if errors.Is(err, pgx.ErrNoRows) {
		return Message{}, ErrConversationNotFound
	}
	if err != nil {
		return Message{}, fmt.Errorf("create message: %w", err)
	}

	event := realtime.Event{
		Type: "message_created",
		Data: MessageCreatedEvent{
			ID:             message.ID,
			ConversationID: message.ConversationID,
			SenderID:       message.SenderID,
			Text:           message.Text,
			CreatedAt:      message.CreatedAt,
		},
	}

	s.publisher.Publish(recipientID, event)

	return message, nil
}
