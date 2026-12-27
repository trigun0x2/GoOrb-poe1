# GoOrb privacy policy

[Русский](#русский) · Windows desktop app · [Source code](https://github.com/trigun0x2/GoOrb-poe1)

GoOrb has no analytics or automatic crash reporting. It connects directly to the services below. Each service can see your IP address, request time and HTTP headers, which may include the GoOrb version. The service controls how long it keeps its own records.

## On your computer

- GoOrb checks the foreground window and process to recognize PoE. While the game is active, a Windows keyboard hook detects shortcuts and tracks keys such as Alt, Enter and Esc. A mouse hook detects clicks outside the panel. GoOrb does not keep a transcript of your typing.
- **Ctrl+D** sends **Ctrl+C** to the game. This replaces the clipboard contents. GoOrb reads the resulting text to identify the item, language and search filters. It sends selected search fields to price services, not the entire clipboard. Windows clipboard history or sync may retain copies.
- Choosing a saved search or triggering a chat shortcut types the search or command into the game. PoE processes submitted chat commands. Close chat first to avoid sending a draft.
- GoOrb stores settings, shortcuts, custom commands, saved searches, player names for highlighting, rates, filter data, rate limit history and diagnostic logs under `%APPDATA%\GoOrb-PoE1`. Player highlights are matched locally. The log can include timestamps, errors, client status, request endpoints and rate limits. Review it before sharing.

## Network requests

| Service | When and what |
| --- | --- |
| [GitHub](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement) | GoOrb checks for updates at startup, every six hours and on request. It downloads the EXE after you approve an update. |
| [poe.ninja](https://poe.ninja/) | For supported estimates GoOrb downloads the price list for the whole league. It sends the league name, not the item. |
| [Grinding Gear Games](https://www.pathofexile.com/legal/terms-of-use-and-privacy-policy) | GoOrb refreshes available leagues automatically, requests hourly exchange data by timestamp and periodically refreshes available Trade filters with the default listing source. Listing searches send your league and item filters. Loading offers sends query and listing identifiers. **Ping Trade** runs a test search. |
| A custom listing source | If you change `listingsURL`, that service receives listing requests. Use only a source you trust. |

Hovering over prices, pinning an empty list or refreshing can start a search. GoOrb keeps cookies from the official Trade site in memory for listing requests until expiry or exit. It does not read browser cookies. If you choose to paste your `POESESSID` cookie for private leagues, GoOrb encrypts it with Windows data protection in `session.dat` and sends it over HTTPS only to Grinding Gear Games' trade search, only for the private leagues you added. Those searches are linked to your account. The cookie is not written to the log. **Forget cookie** deletes it. **Trade ↗** opens a search in your browser with the filters in the URL. External links such as [Telegram](https://telegram.org/privacy) open in your browser or associated app and follow that service’s policies.

## Your choices

- To disable listing requests, quit GoOrb, set `"listingsURL": ""` in `%APPDATA%\GoOrb-PoE1\config.json` and restart. Update checks, league refreshes and price estimates can still use the network. Exit from the tray to stop background requests.
- To erase local app data, quit GoOrb and delete `%APPDATA%\GoOrb-PoE1`. This also removes your settings and saved searches. It does not clear clipboard history, browser history or records held by third parties.
- [Contact the maintainer](https://github.com/trigun0x2/GoOrb-poe1/issues) with questions. Issues are public. Keep personal details and unredacted logs out of posts.

## Русский

GoOrb не собирает аналитику и не отправляет отчёты о сбоях автоматически. Программа напрямую обращается к сервисам из таблицы выше. Они видят IP-адрес, время запроса и HTTP-заголовки, в том числе версию GoOrb, если она указана. Срок хранения записей определяет каждый сервис.

### На компьютере

- GoOrb определяет PoE по активному окну и процессу. Пока игра активна, программа отслеживает горячие клавиши и нажатия Alt, Enter и Esc. Она также распознаёт клики вне панели. Историю набранного текста GoOrb не ведёт.
- При **Ctrl+D** программа отправляет игре **Ctrl+C**. Игра заменяет содержимое буфера обмена описанием предмета. GoOrb определяет предмет, язык и фильтры. Сервисы цен получают выбранные параметры поиска. Полный текст буфера им не отправляется. Windows может сохранять копии в журнале буфера обмена или синхронизировать их.
- При выборе сохранённого поиска или нажатии клавиши команды GoOrb вводит текст в игре. Отправленные команды обрабатывает PoE. Сначала закройте чат, чтобы случайно не отправить черновик.
- В `%APPDATA%\GoOrb-PoE1` хранятся настройки, горячие клавиши, команды, сохранённые поиски, имена игроков для подсветки, курсы, данные фильтров, история лимитов и журнал диагностики. Имена сопоставляются локально. Журнал может содержать время событий, ошибки, состояние клиента, адреса запросов и лимиты. Проверьте его перед отправкой.

### Запросы к сервисам

- GoOrb проверяет наличие обновлений на **GitHub** при запуске, каждые шесть часов и по вашей команде. GoOrb скачивает EXE после подтверждения.
- **poe.ninja** предоставляет оценки цен. GoOrb загружает список цен для всей лиги и передаёт только её название.
- **Grinding Gear Games** получает запросы списка лиг и почасовых курсов с отметкой времени. При стандартном источнике лотов GoOrb периодически запрашивает список доступных фильтров. Поиск передаёт лигу и фильтры предмета, загрузка предложений — идентификаторы запроса и лотов. **Ping Trade** выполняет пробный поиск. Если вы меняете `listingsURL`, запросы лотов получает выбранный вами сервис.

Поиск может начаться при наведении на цены, закреплении пустого списка или обновлении. GoOrb хранит cookies официального сайта торговли для запросов лотов в памяти до истечения их срока или выхода. Cookies браузера программа не читает. Если вы сами вставите cookie `POESESSID` для частных лиг, GoOrb зашифрует его средствами Windows в `session.dat` и будет отправлять по HTTPS только в поиск лотов Grinding Gear Games и только для добавленных частных лиг. Такие запросы связаны с вашим аккаунтом. В журнал cookie не попадает. Кнопка **Забыть cookie** удаляет его. **Трейд ↗** открывает в браузере адрес с фильтрами поиска. Внешние ссылки, включая Telegram, открываются в браузере или соответствующем приложении. На них действуют правила этих сервисов.

### Как управлять данными

- Чтобы выключить запросы лотов, закройте GoOrb, задайте `"listingsURL": ""` в `%APPDATA%\GoOrb-PoE1\config.json` и перезапустите программу. Проверка обновлений, загрузка лиг и оценка цен могут по-прежнему обращаться к сети. Для остановки фоновых запросов выйдите из GoOrb через трей.
- Чтобы удалить локальные данные вместе с настройками и поисками, закройте GoOrb и удалите папку `%APPDATA%\GoOrb-PoE1`. История браузера, журнал буфера обмена и записи сторонних сервисов сохранятся.
- [Вопросы разработчику](https://github.com/trigun0x2/GoOrb-poe1/issues) видны всем. Удалите личные данные из сообщений и журналов перед публикацией.
