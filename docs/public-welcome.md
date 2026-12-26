# Публикация Linglow

## Первый визит

На `/`, `/app/` и `/app/login` гость видит лендинг на русском, английском или испанском. В разделе «Утро на рынке» можно пройти по три задания на испанском и английском. Первая испанская фраза звучит в исполнении рассказчика из курса. Результат доступен до перезагрузки. Проба не меняет курс или статистику аккаунта. Обзор и галерея доступны на русском и английском. Испанская версия страницы по умолчанию открывает английское видео.

На главной «Первые шаги» предлагают добавить *market* или *mercado*, повторить слово и пройти главу по грамматике. Вместо примера можно добавить своё слово. Выполнение подтверждают счётчики слов и пройденных глав в ответе `/api/overview/dashboard`. Начальный уровень A0 сам по себе не означает, что ученик уже начал заниматься. При неполных данных или без сети подсказки скрыты.

Настройка показа хранится в браузере отдельно для каждого пользователя и курса. Подсказки можно вернуть через «Профиль» → «Первые шаги». Кнопка определения уровня учитывает настройку видимости теста в админке.

## Как работает вход

«Начать учиться» открывает выбор между Telegram и Google в обычном браузере. Внутри Mini App и встроенного приложения Android остаётся вход через Telegram. Если `GOOGLE_CLIENT_ID` пустой, сайт сразу показывает Telegram. Если сеть блокирует Google, кнопка Telegram по-прежнему работает.

### Telegram

Браузер и Mini App находят один профиль по Telegram ID. Подтверждение в чате создаёт сессию на устройстве, где открыт сайт. Для этого не нужно знать свой ID или задавать имя пользователя.

1. После нажатия «Войти через Telegram» браузер отправляет `POST /auth/browser/start`. Сервер возвращает ссылку на текущего бота, четырёхзначное число для сверки, срок и секрет. В QR-коде только ссылка. Секрет живёт в памяти страницы.
2. Бот показывает запрос в личном чате с доменом приложения и тем же числом. Подтвердить или отменить запрос может первый открывший его пользователь в том же личном чате. Открытия ссылки недостаточно для выдачи сессии.
3. Видимая вкладка вызывает `POST /auth/browser/poll`, передавая `secret` в теле формы. Сервер однократно выдаёт обычную пару токенов. Закрытие окна или переключение на одноразовый код отправляет `POST /auth/browser/cancel`. Через пять минут запрос истекает.
4. Mini App автоматически входит через `/auth/telegram` с подписанными данными запуска. При ошибке можно повторить попытку. В браузере по-прежнему работает вход по шестизначному коду из бота. Для этого пользователь должен хотя бы раз запустить бота в личном чате.

### Google и сохранение прогресса

1. Действующему пользователю достаточно войти через Telegram и открыть «Профиль» → «Способы входа» → Google → «Подключить». После выбора аккаунта нужно сверить адрес Google и данные Telegram и подтвердить привязку. Оба способа входа ведут к одному `users.id`. Прогресс, тариф, настройки и открытые сессии сохраняются.
2. Если сначала выбрать ещё не привязанный Google, сайт предложит войти в прежний профиль через Telegram и подтвердить привязку там. Новый профиль создаётся только по отдельной кнопке «Создать новый профиль с Google». У него свой прогресс и нет прежней подписки.
3. К профилю, созданному через Google, можно подключить свободный Telegram. Запрос `/api/auth/telegram/start` привязан к пользователю. После подтверждения в чате сайт показывает имя и ID Telegram и запрашивает подтверждение владельца профиля. При конфликте оба профиля остаются без изменений. Автоматического объединения, замены связанного аккаунта и переноса данных между профилями нет.

Google Identity Services возвращает ID token. Сервер [проверяет подпись и данные токена](https://developers.google.com/identity/gsi/web/guides/verify-google-id-token) по открытым ключам Google, включая издателя, аудиторию, срок действия, одноразовый `nonce` и признак подтверждённого адреса. Идентификатором служит `sub`. Совпадение почты не даёт доступ к другому профилю. Браузер не записывает токен Google и одноразовые данные привязки в URL или хранилище.

Для входа используются `POST /auth/google/start`, `verify` и при явной регистрации `create`. Для подключения к текущему профилю используются `POST /api/auth/google/start`, `verify`, `link` с авторизацией. Состояние попытки и разрешение на привязку одноразовые, каждое действует до десяти минут в памяти сервера. После перезапуска нужно повторить попытку.

## Условия выпуска

- Публиковать фронтенд и сервер вместе. Dockerfile собирает интерфейс и встраивает `webapp/dist` в бинарник. Сначала выпустить версию, совместимую с [миграцией 000089](../internal/database/migrations/000089_google_identity.sql), без включения Google. Миграция выполняется автоматически, допускает `NULL` в `telegram_id`, добавляет уникальный `google_sub`, `google_email` и проверку наличия хотя бы одного способа входа. Существующие Telegram ID остаются уникальными. Новые секреты и импорт курсов не требуются.
- Когда все процессы используют новую версию, применить публичный `GOOGLE_CLIENT_ID` в `devops-time-host/apps/linglow/base/configmap.yaml` и перезапустить приложение с новым окружением. [Linglow Web](https://console.cloud.google.com/auth/clients?project=linglow-518823) разрешает только JavaScript origin `https://linglow.qantrix.ru`. Для других окружений использовать отдельный клиент. Секрет и redirect URI для этой схемы не нужны. Проверить доступ браузера к `accounts.google.com` и сервера к `https://www.googleapis.com/oauth2/v3/certs`.
- Google Auth Platform, проект Linglow (`linglow-518823`), [аудитория External](https://console.cloud.google.com/auth/audience?project=linglow-518823). В [настройках бренда](https://console.cloud.google.com/auth/branding?project=linglow-518823) используются [лендинг](https://linglow.qantrix.ru/app/), [политика конфиденциальности](https://linglow.qantrix.ru/privacy), [условия использования](https://linglow.qantrix.ru/terms) и `webapp/public/icons/linglow-192.png`. Право владения `qantrix.ru` подтверждено в Search Console. Не удалять подтверждающую TXT-запись при переносе DNS.
- Статус In production и [публикация бренда](https://support.google.com/cloud/answer/15549049?hl=en) управляются раздельно. После изменения названия, значка или URL проверить черновик, пройти Verify branding и нажать Publish branding после одобрения. Неподтверждённое имя заменяется доменом `qantrix.ru`. Для входа запрашиваются только базовые данные Google. При изменении разрешений, хранения данных или поставщиков актуализировать все три локали в `internal/web/legal/` и уведомление при входе.
- Документы отдаются сервером без авторизации и JavaScript. Для выбора языка используются `?lang=ru|es|en`, затем Accept-Language. При отсутствии предпочтений открывается английская версия. После обновления проверять ссылки на лендинге, в окне входа и в профиле.
- Проверить `WEBAPP_PUBLIC_URL`, домен Mini App у бота, доступность `/app/` и `/auth/browser/*` через HTTPS. Для Linglow в ссылках на финальном кадре указаны `linglow.qantrix.ru` и `@linglow_bot`. При смене адреса обновить метаданные страницы, подсказку для входа по коду и ролики.
- Запросы на подтверждение хранятся в памяти одного процесса. Нужна одна реплика приложения с активным `getUpdates`, отключённым webhook и выключенным режимом переезда. При рестарте незавершённый вход надо повторить. При временном перекрытии реплик во время обновления дождаться ухода старого процесса и начать новую попытку. Для постоянного масштабирования потребуется общее хранилище запросов. В режиме webhook остаются Mini App и вход по коду.
- После выпуска проверить в приватном окне реальный переход по QR на другом устройстве, отмену, затем подтверждение нового запроса. Сверить пользователя и его прогресс в браузере и Mini App. Открыть ролики, перемотать вперёд и включить субтитры. На Android проверить возврат из Telegram и случай без установленного Telegram. Встроенный APK получает MP4 и VTT по сети.
- Проверить на домене с действующим профилем Telegram, что после подключения Google и нового входа в приватном окне совпадают ID профиля, прогресс и тариф. Повторить вход через Telegram. На отдельном тестовом аккаунте проверить явную регистрацию с Google и привязку свободного Telegram.
- Для отката после первой регистрации без Telegram сохранить совместимую с `NULL` версию сервера, миграцию и тот же клиент Google. Старый образ не умеет читать такие профили. Отключение клиента закроет им единственный способ входа до его восстановления. Ссылки на незавершённый вход перестают действовать при рестарте.

## Проверки и пересборка

Команды выполняются из корня проекта. Для `npm run build` использовать чистую рабочую копию, сборка заменяет `webapp/dist`. В Git сохранять исходники и `webapp/public/tour`. Для проверки роликов нужен браузер с поддержкой H.264 и AAC. По умолчанию используется установленный Chrome.

```sh
(cd webapp && npm ci && npm run lint && npm test && npm run build)
go test -tags=test -count=1 -run 'TestPublicTourRange|TestDashboardPlacementVisibility|TestBrowserLogin|TestBrowserLink|Test.*WebAppManifest|TestGoogle' ./internal/web ./internal/bot ./internal/service ./internal/database ./internal/repository ./internal/googleauth
npm install --prefix .local/tour-tools --no-save playwright@1.64.0
export NODE_PATH="$PWD/.local/tour-tools/node_modules"
TOUR_PREVIEWS="$PWD/.local/tour-work/previews" node tools/tour/check.mjs
```

Сценарий браузера использует тестовые ответы API, проверяет размеры экрана, языки, пробный урок, галерею, перемотку, отмену входа, повторную попытку, OTP, другую вкладку, Mini App, вход и регистрацию через Google, подключение в обе стороны и блокировку скрипта Google. Тесты сервера используют PostgreSQL, локальную имитацию Telegram API и тестовые ключи для проверки токенов. Эти проверки не затрагивают реальные аккаунты.

### Снимки и видео

[Русский обзор](../webapp/public/tour/linglow-ru.mp4) · [English tour](../webapp/public/tour/linglow-en.mp4) · [Превью ссылки](../webapp/public/tour/preview.jpg)

Оба ролика длятся 36 секунд, 1920×1080, 30 кадров/с, H.264 и AAC. Язык меняется в титрах и на экранах приложения. Учебные переводы в самой карточке русские в обеих версиях курса. Для испанской реплики и музыкальных пометок предусмотрены дорожки WebVTT. Русской и английской дикторских дорожек нет.

Для пересборки нужны Chromium из Playwright, `cwebp` и `ffmpeg` с libx264. Сценарий снимает настоящий интерфейс с учебными данными и блокирует обращения за пределы локального сервера. Сначала проверить кадры в `.local/tour-work`. После изменения вёрстки проверить границы обрезки и положение подсветки в `render.mjs`. После изменения реплик проверить тайминги в обоих VTT. Затем повторить сборку сайта и проверку.

```sh
.local/tour-tools/node_modules/.bin/playwright install chromium
node tools/tour/capture.mjs
node tools/tour/render.mjs --proof
node tools/tour/render.mjs
```

Исходный звук фразы взят из [Foto del mercado](../internal/grammarbundle/es/assets/reading/free_es_a1_foto_del_mercado_1782925049/seg_01_narrator.mp3) и скопирован в `market.mp3`. Инструментальная музыка создана для ролика через Sound. Без аргументов скрипт повторно использует готовую звуковую дорожку из русского MP4 без перекодирования. Для нового сведения можно передать путь к 36-секундному инструментальному WAV первым аргументом.

### Иллюстрация

[Панорама города](../webapp/public/tour/coast.webp) создана встроенным инструментом ImageGen по [иллюстрации из проекта](../webapp/src/assets/linglow/art/city-map-826x664.jpg) и сохранена в WebP. Lumi, надписи и кнопки размещены отдельно.

<details>
<summary>Промпт для панорамы</summary>

Extend and recompose this specific sunny seaside Mediterranean city watercolor illustration for the Linglow language app. A high-end double-page landscape storybook spread, wide 2:1, flat scan. Use the same hand-painted detailed warm ink and transparent watercolor manner, but with fresh luminous greens, pops of vermilion and indigo, turquoise-blue sea, ivory paper. Crucial asymmetric layout: keep leftmost 42% mostly empty warm ivory paper, for later typography, no text now. Painting in right 58% organically dissolves towards the left via wispy soft irregular drybrush edges. The right edge is fully painted, full bleed. Lower edge dissolves in loose irregular brushstrokes into blank creamy paper. At right, overlapping terracotta rooftops lead down to a walkable plaza, recognizable striped coral-red and cream awning over a tiny cafe with chairs and fresh greenery at right foreground, stone tower with terracotta cap in upper-right third, trees, a few colorful flowers. Look beyond to the sea on the middle horizon, sailboats visible, hazy distant headlands, luminous blue sky, two tiny soaring swallows. Strong readable shapes at a distance, inviting and sophisticated European travel sketchbook. A leafy citrus tree branch with a few bright ripe orange fruits comes down from the very top right corner like a natural border. Balanced with plenty of light sky and sea at center-right for layering a separate character later. Absolutely no lettering, people, animals other than the two tiny swallows, no labels, no signs, no UI, no border, no typography or graphic elements, no page crease. Illustration only.

</details>
