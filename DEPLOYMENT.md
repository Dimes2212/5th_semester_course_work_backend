# Развёртывание CampusLost на Windows

## 1. Установить Docker Desktop

На Windows x86-64 включите виртуализацию и установите WSL 2. В PowerShell от администратора выполните:

```powershell
wsl --install --no-distribution
wsl --update
```

Перезагрузите компьютер, если Windows попросит. Установите [Docker Desktop](https://docs.docker.com/desktop/setup/install/windows-install/), включите **Use the WSL 2 based engine**, используйте Linux containers и дождитесь запуска Docker. На хосте нужны Docker Desktop, Git и для публичного доступа Tuna. [Инструкция Microsoft по WSL](https://learn.microsoft.com/en-us/windows/wsl/install)

```powershell
docker version
docker compose version
git clone https://github.com/Dimes2212/5th_semester_course_work_backend.git
cd 5th_semester_course_work_backend
Copy-Item .env.example .env
notepad .env
```

Для приватного репозитория войдите в GitHub через настроенный Git-клиент.

## 2. Заполнить .env

- Оставьте `APP_ENV=production`. По умолчанию API будет доступен на `http://127.0.0.1:8080`. PostgreSQL доступен контейнерам по `postgres:5432`.
- Задайте разные случайные значения для `POSTGRES_PASSWORD` (от 20 байт) и `JWT_SECRET` (от 32 байт). Например, менеджер паролей может сгенерировать два независимых значения по 48 символов. Секреты в `.env` с символами `$`, `#`, `@`, `:` можно заключить в одинарные кавычки, чтобы Compose прочитал их буквально. Compose передаёт пароль отдельной переменной, поэтому URL-кодирование для него не требуется.
- Заполните `S3_ENDPOINT` (без `https://`), `S3_REGION`, `S3_BUCKET`, `S3_ACCESS_KEY_ID` и `S3_SECRET_ACCESS_KEY`. Оставьте `S3_USE_SSL=true`. Ключ B2 должен быть ограничен нужным bucket и разрешать проверку bucket, чтение, загрузку и удаление объектов.
- В Compose `HTTP_ADDRESS` задан как `:8080`, а подключение к БД идёт через `PG*` переменные. `DATABASE_URL`, `HTTP_ADDRESS`, `TLS_CERT_FILE` и `TLS_KEY_FILE` из `.env` остаются настройками прямого запуска Go. Для ручного `DATABASE_URL` специальные символы в логине и пароле кодируются как компоненты URL.
- На существующем volume `POSTGRES_PASSWORD` задаёт ожидаемый пароль клиента. Образ PostgreSQL использует его для создания роли только при первом запуске пустого каталога. Для смены пароля существующей базы сначала измените пароль роли через `\password` в psql, затем обновите `.env` и пересоздайте контейнеры.
- Храните `.env` и дампы в закрытом каталоге. Для проверки конфигурации используйте `docker compose config --quiet`; полный вывод `docker compose config` содержит значения секретов.

Если нужен импорт с Mac, сначала выполните раздел 4. Для новой базы сразу переходите к запуску.

## 3. Запустить стек

```powershell
docker compose up -d --build
docker compose ps -a
curl.exe --fail http://127.0.0.1:8080/health
```

Compose ждёт PostgreSQL, запускает одноразовый `migrate up` и после его успешного выхода запускает API. Успешный `migrate` показывает `Exited (0)`; при повторном запуске сообщение `no change` штатное. Дождитесь состояния `healthy` у backend. Скрипт ниже ждёт Docker Desktop и готовность API автоматически.

```powershell
powershell.exe -NoProfile -File .\start.ps1
```

Создайте администратора или задайте новый пароль перенесённому администратору. Возьмите отдельный случайный ASCII-пароль длиной 24–72 символа. Пароль вводится скрыто и передаётся по stdin.

```powershell
$adminEmail = Read-Host 'Administrator email'
$adminPassword = Read-Host 'New administrator password' -AsSecureString
try {
    ([System.Net.NetworkCredential]::new('', $adminPassword)).Password |
        docker compose exec -T backend /usr/local/bin/campuslost admin-set $adminEmail
    if ($LASTEXITCODE -ne 0) { throw 'Administrator setup failed.' }
} finally {
    Remove-Variable adminPassword
}
```

Миграция 6 отключает учётную запись администратора из старой миграции и отзывает её refresh-сессии. Аккаунт, объявления и диалоги сохраняются. Команда `admin-set` позволяет вернуть доступ по прежнему адресу или создать администратора на новом адресе. Если указанный email принадлежит обычному или удалённому пользователю, команда завершится с ошибкой. При экстренной ротации администратора смените также `JWT_SECRET` и пересоздайте backend, чтобы отозвать ранее выданные access-токены.

## 4. Перенести базу с macOS

На Mac из старого проекта при работающем PostgreSQL выполните `make db-backup`. Перенесите файл `.dump` на Windows по защищённому каналу и заполните новый `.env` с новыми production-секретами. Для чтения перенесённых фотографий укажите тот же B2 bucket с действующим ключом. Дамп БД хранит ключи объектов, сами изображения остаются в Backblaze.

На Windows до первого полного запуска выполните:

```powershell
docker compose up -d --wait postgres
.\scripts\restore.ps1 -Path 'D:\backup\campuslost.dump'
docker compose up -d --build
```

Скрипт проверяет, что backend остановлен и база пуста, и запрашивает подтверждение. Архив передаётся через `docker compose cp`, восстановление идёт одной транзакцией. Версия миграции восстанавливается из архива, затем Compose применяет только оставшиеся миграции. Если база уже содержит данные, используйте отдельную пустую базу или подготовьте план переноса. Существующий volume можно сохранить командой `docker compose down` без флага удаления томов.

Создание нового бэкапа на Windows:

```powershell
.\scripts\backup.ps1
.\scripts\backup.ps1 -Path 'D:\backup\campuslost.dump'
```

## 5. Подключить Tuna

Установите CLI и откройте новое окно PowerShell, чтобы обновился PATH. Войдите под своей учётной записью. [Официальная установка Tuna CLI](https://tuna.am/docs/guides/install/install-cli/)

```powershell
winget install --id yuccastream.tuna
```

```powershell
tuna login
$domain = Read-Host 'Your permanent Tuna domain'
tuna http 8080 "--domain=$domain" --https-redirect --inspect=false
```

Возьмите полное постоянное имя в разделе «Домены» кабинета Tuna. В Android укажите `https://<домен>` и `wss://<домен>/api/v1/ws`. `--https-redirect` перенаправляет HTTP на HTTPS, а отключение инспектора предотвращает запись заголовков Authorization и тел запросов в нём. HTTP-туннель поддерживает WebSocket Upgrade. [HTTP-туннели Tuna](https://tuna.am/docs/tunnels/http/) · [Инспектор Tuna](https://tuna.am/docs/tunnels/http/inspect/)

Проверьте `https://<домен>/health` и Android с мобильного интернета. Проверьте логин, загрузку фотографии и доставку сообщения при открытом WebSocket на другом устройстве. WebSocket отправляет ping каждые 25 секунд, а его запись ограничена 5 секундами. API принимает фото до 5 МиБ, общий лимит multipart — 6 МиБ. На получение HTTP-запроса отведено 20 секунд, на загрузку в B2 — 45 секунд, на запись HTTP-ответа — 75 секунд.

Rate limit использует IP прямого подключения к API. Если через Tuna несколько клиентов приходят с одного адреса, у них будет общий лимит.

## 6. Обновление, остановка и автозапуск

```powershell
docker compose ps -a
docker compose logs -f --tail 100 backend
docker compose logs migrate
```

Для обновления сделайте дамп и остановите backend перед обновлением схемы:

```powershell
.\scripts\backup.ps1
docker compose stop backend
git pull --ff-only
docker compose up -d --build
```

Для штатной остановки остановите Tuna и выполните `docker compose down`. При ошибке `migrate` проверьте его логи и состояние схемы до повторного запуска.

В Docker Desktop включите **Start Docker Desktop when you sign in to your computer**. В Windows Task Scheduler создайте задачу с триггером **At log on** под тем же пользователем, который выполнил `tuna login`. Укажите программу `powershell.exe` и аргументы:

```text
-NoProfile -File "C:\Projects\5th_semester_course_work_backend\start.ps1" -TunaDomain "ВАШ_ПОСТОЯННЫЙ_ДОМЕН"
```

Укажите свой полный путь. В настройках задачи включите повтор при сбое, отключите ограничение времени выполнения и выберите режим без запуска второй копии. Скрипт дождётся Docker и API, затем запустит Tuna в том же процессе задачи. Docker Desktop и эта задача стартуют при входе пользователя в Windows. `restart: unless-stopped` действует после запуска Docker Engine. В **Настройки → Система → Питание** отключите сон от сети и проверьте, что машина после перезагрузки действительно выходит в сеть. [Настройки Docker Desktop](https://docs.docker.com/desktop/settings-and-maintenance/settings/)

Перед отправкой приложения в RuStore проверьте доступность публичного адреса с мобильной сети и подготовьте отдельный обычный аккаунт для проверки. При переносе демо-базы проверьте, какие известные тестовые аккаунты доступны, и отключите лишние через админку. Храните резервные копии вне Windows-компьютера и периодически проверяйте восстановление на отдельной базе.

## Smoke-проверка с машины разработчика

Используйте отдельный Compose-проект, отдельный volume, свободный `BACKEND_PORT` и production-секреты. Smoke создаёт три временных аккаунта, объявление, чат и сообщение. Он загружает, читает и удаляет только собственное тестовое фото.

```bash
go run ./scripts/smoke -url http://127.0.0.1:18080 -proxy
```

`-proxy` добавляет временный локальный HTTPS reverse proxy. Для проверки настоящего туннеля на отдельном тестовом развёртывании передайте его HTTPS-адрес без этого флага.

## Документы, согласие и модерация

После публикации политики и отдельного согласия укажите в `.env` публичные HTTPS-ссылки `LEGAL_PRIVACY_URL` и `LEGAL_CONSENT_URL`, версию согласия `LEGAL_CONSENT_VERSION` и контакт `LEGAL_SUPPORT_EMAIL`. Каждой редакции согласия нужен отдельный стабильный адрес. Пересоздайте backend командой `docker compose up -d --build` и проверьте ответ `GET /api/v1/legal` и открытие обеих ссылок без авторизации. При неполной конфигурации ручка документов и регистрация с указанной версией возвращают `503`. Для изолированного smoke-прогона настройте тестовую конфигурацию документов.

Сервер сохраняет время и версию согласия при регистрации. Существующих пользователей нужно учесть отдельно при подготовке документов. При удалении аккаунта диалоги и связанные жалобы удаляются сразу, а объявления скрываются. Через календарный год с даты удаления фоновая задача окончательно удаляет оставшиеся данные аккаунта в PostgreSQL и все версии связанных фото в Backblaze B2. Если удалённый аккаунт раньше модерировал чужую жалобу, решение сохраняется без ссылки на модератора.

Очистка запускается при старте API и затем каждый час. Первый запуск обработает и ранее удалённые аккаунты, у которых этот срок уже истёк. Для B2 нужны права на перечисление версий и удаление объектов. При сбое хранилища задача сохраняет записи для повторной попытки. Бэкапы вне API живут по правилам их хранилища. Настройте их ротацию отдельно и учитывайте срок хранения копий при подготовке политики.

На стенде проверьте личную блокировку в двух диалогах одной пары, включая старые маршруты отправки и создания диалога, затем подачу жалобы и решение администратора. Для RuStore опубликуйте также правила допустимого контента, укажите контакты модерации и добавьте ссылку на политику в карточку приложения. [Правила модерации RuStore](https://www.rustore.ru/help/developers/publishing-and-verifying-apps/requirement-apps)
