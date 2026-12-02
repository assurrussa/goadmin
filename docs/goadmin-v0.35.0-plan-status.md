# GoAdmin v0.35.0 — сверка реализации с планом

1 декабря 2026 г. опубликован `v0.35.0` на коммите `d6c5605f541489c02239216404e382d213b9b618`. В тег вошли изменения PR #109–#113, итоговая реализация и английская галерея. [Релиз][release] · [PR #114][implementation] · [PR #119][screens-pr]

На момент выпуска v0.35.0 в плане были отмечены 49 из 59 пунктов. Из оставшихся десяти групповой выбор Remote-прав закрыт в v0.36.0. В первой спецификации подтверждены 10 из 12 критериев. Два составных критерия остались открыты из-за перечисленных ниже ограничений. [Итоговый план][plan] · [Первая спецификация][spec]

## Что вошло в выпуск

| Блок | Что получил оператор или разработчик |
| --- | --- |
| Дизайн | Ocean 2.0 для Sidebar и Topbar, пять штатных схем, ColorPicker, раздельные ссылки и фон Light/Dark, живой предпросмотр, Apply с проверкой версии, сброс и восстановление черновика. [Branding][theme] · [Галерея][gallery] |
| MCP на смену | Один stdio-клиент для нескольких ресурсов, отдельные права на операции, группы, детали прав, личные шаблоны, выдача и отзыв доступов. [Руководство][actions] |
| Мутации | Подтверждаемое снятие товара с публикации и отдельно делегированные операции над своим черновиком. Проверяются область, право и ревизия. Результат восстанавливается по исходному UUID, в том числе после потери ответа. [Запись реализации][notes] · [Приёмка][acceptance] |
| Remote MCP | Опциональный Streamable HTTP с OAuth PKCE, встроенный issuer Fosite, регистрация ChatGPT Web, предзарегистрированный Codex CLI, хранение и отзыв grants в PostgreSQL. [ADR][remote] · [Результаты на реальных клиентах][live] |
| Изображения | GoUploads/TUS принимает файл по временной приватной ссылке после входа в админку. Файл сохраняется отдельно от черновика. Для подготовки загрузки и прикрепления выдают разные разрешения. [Сценарий starter][starter-remote] |

## Приёмка и публикация

| Этап | Что подтверждено | Оставшаяся проверка |
| --- | --- | --- |
| A · R0 | База `308b709`, релиз `v0.33.0`, проверки обеих оболочек и подготовка единственного тега `v0.35.0`. Репетиция перехода с `v0.33.0` на `4c40e8e` и отката сохранила вход, HEX, черновик и аудит. От `4c40e8e` до тега изменились документация, изображения и smoke-скрипт. [Запись реализации][notes] · [Сравнение ревизий][runtime-compare] | Для предыдущей выкладки владелец подтвердил SHA `cdbcfa2` и ID образа из метаданных контейнера. Docker не вернул запись образа по этому ID. Digest манифеста и идентичность новой выкладки по образу не подтверждены. |
| B · UX и операции | Редактор, схемы, шаблоны, scoped-чтение, делегированные и подтверждаемые операции. Есть проверки конкуренции, повторов, потери ответа, отзыва и изоляции разрешений, а также внешний Go-потребитель публичных импортов. [Матрица MCP][acceptance-mcp] · [Публичный manifest][public-sdk] | Оставшиеся проверки UI указаны ниже. |
| C · Выбранный дизайн | Владелец выбрал Ocean 2.0. Есть снимки baseline, сравнение с Professional и браузерные проверки обеих оболочек на `eb0431e` с тем же runtime, что и в теге. Все четыре измеренные медианы взаимодействий уложились в записанные бюджеты. UX-05 завершён как исследование. Плотность остаётся личной настройкой, ширина и радиусы управляются CSS Presentation Pack. [Проверки перед мерджем][implementation] · [Сравнение ревизий][browser-compare] · [Галерея][gallery] · [Геометрия][notes] | Отдельный замер производительности редактора на мобильном, числовое сравнение действий и стоимости двух концепций, расширенная матрица опциональных модулей. |
| D · Remote MCP и файлы | На публичном Dokploy Codex CLI прошёл OAuth, чтение, обновление токена и отзыв. CLI инициировал приватную загрузку 115-байтного PNG через браузер, прикрепил файл, ChatGPT Web прочитал ревизию 2. SHA-256 GoAdmin совпал с исходником. Прямой PNG из ChatGPT Web совпал с тем же SHA-256 на отдельном probe v6. [Приёмка PR #114][live] · [Исходник probe v6][probe] | Отдельной приёмки ждут оставшиеся сочетания клиента и файлового пути, перечисленные ниже. |
| E · Выпуск | `make publish-readiness VERSION=v0.35.0` прошёл на `d6c5605`. После публикации `make release-readiness VERSION=v0.35.0` прошёл, включая чистого Go-потребителя. Опубликованный starter/stdio прошёл HTTPS smoke `python3 scripts/starter-smoke/confirmed-https.py --published v0.35.0 --draft-mcp`, включая приватную загрузку, проверку байтов, прикрепление и отзыв. В отдельном локальном HTTPS-прогоне стартер из публичного Go-модуля подтвердил OAuth discovery, отказ без токена, согласие PKCE S256 и чтение синтетического черновика. [Регламент][releasing] · [Релиз][release] · [Метаданные Go proxy][go-proxy] | На фактической выкладке остаются отдельные проверки прокси, обоих Presentation Packs и полного набора browser review и запрещённых сценариев. |

Для выкладки AdminStarter на `cdbcfa2` владелец подтвердил одну реплику `admin` и PostgreSQL для сессий. Владелец сообщил о следующей выкладке с настройкой доверенного прокси. После неё проверены публичный HTTPS, одно разрешение на смену, синтетический `search_products` и отказ клиенту после отзыва. Правила `X-Real-IP` сверены по конфигурации и версии Traefik. Фактический TCP peer и заголовки на стороне GoAdmin не наблюдались отдельно. [Требования к прокси и стенду][starter-proxy] · [Регламент][releasing]

## Пункты плана без отметки

Таблица фиксирует открытые пункты на момент выпуска v0.35.0. Номера соответствуют порядку 59 исходных чекбоксов в итоговом плане. Они не меняют его идентификаторы `R0`, `UX-01`–`UX-05` и `MCP-01`–`MCP-05`.

| № | Пункт | Результат и оставшиеся проверки |
| --- | --- | --- |
| 1 | R0. Идентичность HTTPS-стенда | Записать точный образ актуальной выкладки и результат проверки от контейнера до манифеста. Для старого деплоя доступен ID запущенного образа. |
| 9 | UX-01. Контраст в предпросмотре | Живой preview и неблокирующее предупреждение работают для контраста ссылки с поверхностью карточки. Проверить, нужны ли такие же подсказки для остальных настраиваемых цветовых пар. [Проверка контраста в preview][preview] |
| 18 | UX-03. Мобильная приёмка preview | Каскад, overrides, черновики, клавиатура, мобильные размеры и touch проверены. Отдельного замера производительности редактора на мобильном в записи нет. [Матрица проверок][acceptance-design] |
| 20, 25 | UX-04. Полнота инвентаризации и внедрения | Ocean 2.0 применён как общее оформление и проверен на основных и связанных страницах. Нужна явная матрица оставшихся опциональных модулей и их состояний. [Матрица проверок][acceptance-design] |
| 23 | UX-04. Сравнение вариантов | Ocean 2.0 выбран по реальным снимкам. Количественное сравнение числа действий и стоимости внедрения обеих концепций не зафиксировано. [Выбор][notes] |
| 32 | MCP-01. Выбор операций | Группы, отдельные разрешения, счётчик и детали есть в обеих формах. На момент v0.35.0 групповой выбор был в форме выдачи на смену. **Закрыто в v0.36.0.** Выбор группы включён и для Remote OAuth. Право обновлять токен выдаётся отдельно. [PR #122][group-consent] |
| 54 | MCP-04. Матрица реальных клиентов | Codex CLI прошёл полный записанный цикл подключения, обновления и отзыва. ChatGPT Web зарегистрировал клиент, прочитал черновик и был отозван. Для ChatGPT Web в записи нет отдельных результатов refresh, replay и запроса после отзыва. Негативные серверные сценарии покрываются интеграциями. [Запись Dokploy][live] · [OAuth-тесты][oauth-tests] |
| 55 | MCP-05. GoUploads и S3 | На изолированном SeaweedFS чтение по подписанной ссылке вернуло исходные байты, а анонимные GET, HEAD и listing вернули 403. Для текущего выпуска владелец согласовал локальное хранилище AdminStarter. Проверка media-resizer и scoped public-media policy относится к отдельному сценарию на совместимом S3. [Результаты GoUploads][notes] |
| 57 | MCP-05. Байты из клиентов | Codex CLI инициировал временную загрузку, браузер передал исходный PNG через TUS, GoAdmin вернул совпадающий SHA-256. Нативное вложение ChatGPT с тем же хешем проверено на отдельном probe. Файл, сгенерированный клиентом, оставлен без отдельного прогона. Нативный адаптер для starter остаётся опциональным, принятый путь использует браузер. [Результаты приёмки][live] · [Архитектурное решение][remote-files] |

Совместимость сохранённых HEX дополнительно проверена при переходе с `v0.33.0` и откате. Отдельный повтор с данными промежуточной сборки между UX-02 и UX-04b не зафиксирован. `MCP-05` проверен сквозным сценарием в published stdio. Оператор создал черновик, MCP выполнил разрешённые перенос файла и правки, затем оператор опубликовал товар. На Dokploy зафиксированы перенос и прикрепление к существующему черновику по Remote MCP. [Репетиция обновления][notes] · [Сценарий публикации][upload-smoke] · [Запись Dokploy][live]

## Первая спецификация дизайна и MCP

- **D-01–D-10.** Выпущены эталон Products, семантические роли и каскад CSS, branding и обратная совместимость, preview и общие компоненты, формы и Presentation Packs. Сравнительные снимки, браузерную матрицу, десять клавиатурных циклов диалога и профиль взаимодействий записали для обеих оболочек. Числовые замеры финального поведения сняты на `eb0431e`, с тем же runtime, что и в теге. Расширенные критерии UX-04 указаны выше. [Требования D-01–D-10][acceptance-design] · [Проверки перед мерджем][implementation]
- **M-01–M-12.** Выпущены много-resource клиент, типизированная регистрация и привязка к обработчикам, каталог и отзыв, права и проекции, восстановление по исходному UUID и интеграционные проверки. Legacy-инструменты остаются стабильными. Защищённые схемы делегированных операций доступны при действующем разрешении. **M-13–M-14** подтверждены локально и опубликованным потребителем. Стендовая часть выполнена частично, её результаты указаны выше. [Требования M-01–M-14][acceptance-mcp] · [Защищённые схемы][protected-tools]
- Поддерживаемый профиль — один активный web-процесс. Штатный shift хранит grant в памяти процесса. Remote OAuth использует PostgreSQL. Записка по multi-replica объясняет требования к будущей распределённой работе. [Архитектурное решение][replicas]

В сравнении на `eb0431e` для открытия диалога, открытия формы, ввода и смены темы медианы составили **63 / 81 / 33 / 56 мс** для Sidebar и **61,5 / 96,5 / 33 / 55,5 мс** для Topbar. Бюджеты из baseline составляли **85 / 114 / 51 / 82 мс** в том же порядке. Каждое взаимодействие измеряли десять раз. [Проверки перед мерджем][implementation] · [Бюджеты и baseline][replicas]

## Статус v0.36.0

Опубликован `v0.36.0` на коммите `dd34b056d536afff675b7deda3e4ece710af289c`. `make publish-readiness VERSION=v0.36.0` прошёл на кандидате. `make release-readiness VERSION=v0.36.0` подтвердил установку из опубликованного тега и чистого Go-потребителя. Опубликованный стартер прошёл отдельный HTTPS-прогон для stdio, включая снятие с публикации, приватную загрузку и отзыв доступа. [План v0.36.0][plan-036] · [Релиз v0.36.0][release-036] · [PR #123][operator]

- **Навигация (11).** Публичный контракт сохраняет исходные фильтры, сортировку и страницу при возврате из карточки или редактора. В стартере приняты Products и переход из пользовательского отчёта. В SportSite по тегу `v0.0.63` обновление установлено, проверены фильтр и сортировка, сохранение номера пустой страницы и возврат на первую. Непустую вторую страницу, отмену, сохранение, хлебные крошки и историю браузера проверили локально. WebKordon обновлён до v0.36.0, основные экраны открылись на рабочей выкладке. Возврат из истории IP к тому же состоянию списка трафика остаётся открытым. [SportSite #53][sportsite] · [Тег SportSite][sportsite-release] · [WebKordon #72][webkordon]
- **Диагностика и DX (12).** Экран выданного доступа перепроверяет права текущего оператора, объясняет состояние операции и даёт повторить проверку. README и Compose закрепляют опубликованный стартер и отдельную настройку HTTPS-прокси. После обновления Context7 сверены ответы о запуске `v0.36.0`, Remote MCP и подключении одобрения заявок. [Реализация][operator] · [Документация #124][docs-036] · [Индекс Context7](https://context7.com/assurrussa/goadmin)
- **Подтверждаемые действия (4).** Стартер добавляет опциональное `request-approve-mcp`. Одобрение заявки и снятие товара с публикации используют общий экран изменений до и после, подтверждение оператора и квитанцию по исходному UUID. На HTTPS-стенде обе операции прошли через ChatGPT Web и Codex CLI на синтетических записях. Локально оба действия прошли в Sidebar и Topbar. Для кандидата Dokploy зафиксированы SHA, ID образа, одна реплика и совпадение собранных UI-ресурсов. [PR #123 и запись приёмки][operator]

Обновления зависимости до `v0.36.0` также влиты в [Home Tools](https://github.com/assurrussa/home-tools/pull/1), [AuthHub](https://github.com/assurrussa/authhub/pull/84), [NotifyHub](https://github.com/assurrussa/notifyhub/pull/69), [VaultKey](https://github.com/assurrussa/vaultkey/pull/25), [TSOP](https://github.com/assurrussa/tsop/pull/93), [SEO Center](https://github.com/assurrussa/seo-center/pull/221), [Cascade VPN Monitor](https://github.com/assurrussa/cascade-vpn/pull/8), [GoWebhooks](https://github.com/assurrussa/gowebhooks/pull/17) и [GoCMS](https://github.com/assurrussa/gocms/pull/11). Эти ссылки подтверждают мерж. Приёмка рабочих выкладок в этой сверке записана для SportSite и WebKordon.

## Что дальше

1. **Оставшаяся приёмка дизайна и стенда.** Отдельно проверить фактический прокси-заголовок и peer на стороне GoAdmin, оставшиеся запрещённые сценарии, опциональные экраны и производительность редактора на мобильном. Четыре успешных прогона двух Remote MCP-операций в v0.36.0 дополняют приёмку v0.35.0. Полная матрица реальных клиентов и S3-сценарии по-прежнему перечислены выше.
2. **Открытые части направлений 11 и 12.** Проверить перенос навигационного контракта на возврат из истории IP в WebKordon. Персонализация дашбордов, поиск по зарегистрированным данным, общая страница диагностики модулей и генерация заготовок требуют отдельного согласования. [Исходный отчёт][report]
3. **Вернуться к расширениям по подтверждённой потребности.** Нативный адаптер файлов ChatGPT для starter, multi-replica, новые контролы геометрии и отложенные направления 2, 3, 5–10 остаются отдельными решениями. Для текущего starter проверенный файловый путь — браузерный handoff. [Архитектура файлового пути][remote-files] · [Исходный отчёт][report]

[plan]: goadmin-next-iteration-2026-11-30.md
[spec]: goadmin-design-mcp-plan-spec.md#11-критерии-завершения
[report]: goadmin-development-report-2026-11-29.md
[release]: https://github.com/assurrussa/goadmin/releases/tag/v0.35.0
[implementation]: https://github.com/assurrussa/goadmin/pull/114
[screens-pr]: https://github.com/assurrussa/goadmin/pull/119
[gallery]: https://github.com/assurrussa/goadmin/tree/v0.35.0/docs/screenshots/v0.35.0
[theme]: https://github.com/assurrussa/goadmin/blob/v0.35.0/docs/theme-customization.md
[actions]: https://github.com/assurrussa/goadmin/blob/v0.35.0/docs/confirmed-actions.md
[notes]: https://github.com/assurrussa/goadmin/blob/v0.35.0/docs/implementation-notes.md#v0350-implementation
[acceptance]: https://github.com/assurrussa/goadmin/blob/v0.35.0/docs/design-mcp-acceptance.md
[acceptance-design]: https://github.com/assurrussa/goadmin/blob/v0.35.0/docs/design-mcp-acceptance.md#design-requirements
[acceptance-mcp]: https://github.com/assurrussa/goadmin/blob/v0.35.0/docs/design-mcp-acceptance.md#mcp-requirements
[protected-tools]: https://github.com/assurrussa/goadmin/blob/v0.35.0/features/mcp/delegated_stdio.go#L115-L175
[remote]: https://github.com/assurrussa/goadmin/blob/v0.35.0/docs/remote-mcp-architecture.md
[remote-files]: https://github.com/assurrussa/goadmin/blob/v0.35.0/docs/remote-mcp-architecture.md#remote-file-delivery
[live]: https://github.com/assurrussa/goadmin/pull/114#issuecomment-7302399746
[probe]: https://github.com/assurrussa/goadmin-mcp-probe/commit/fdd9e65d4220cf4f23eb9cd3cc932ac2274fd156
[starter-remote]: https://github.com/assurrussa/goadmin/blob/v0.35.0/examples/starter/README.md#remote-mcp-source-candidate
[starter-proxy]: https://github.com/assurrussa/goadmin/blob/v0.35.0/examples/starter/README.md#connect-a-local-mcp-client-to-product-activity
[public-sdk]: https://github.com/assurrussa/goadmin/tree/v0.35.0/reference/externalconsumer
[runtime-compare]: https://github.com/assurrussa/goadmin/compare/4c40e8e...v0.35.0
[browser-compare]: https://github.com/assurrussa/goadmin/compare/eb0431e...v0.35.0
[replicas]: https://github.com/assurrussa/goadmin/blob/v0.35.0/docs/implementation-notes.md#design-and-multi-resource-mcp-candidate
[preview]: https://github.com/assurrussa/goadmin/blob/v0.35.0/resources/src/js/components/profile/BrandingPreview.vue#L39-L52
[group-consent]: https://github.com/assurrussa/goadmin/pull/122
[oauth-tests]: https://github.com/assurrussa/goadmin/blob/v0.35.0/features/mcp/remote_module_integration_test.go
[upload-smoke]: https://github.com/assurrussa/goadmin/blob/v0.35.0/scripts/starter-smoke/draft-product-mcp.mjs#L175-L187
[releasing]: https://github.com/assurrussa/goadmin/blob/v0.35.0/RELEASING.md#v0350-design-and-mcp-candidate
[go-proxy]: https://proxy.golang.org/github.com/assurrussa/goadmin/@v/v0.35.0.info
[plan-036]: https://github.com/assurrussa/goadmin/blob/610fc0e418e9f6d634484f33c558f251f3098fe5/docs/maintainers/goadmin-v0.36-operator-plan.md
[release-036]: https://github.com/assurrussa/goadmin/releases/tag/v0.36.0
[operator]: https://github.com/assurrussa/goadmin/pull/123
[docs-036]: https://github.com/assurrussa/goadmin/pull/124
[sportsite]: https://github.com/assurrussa/sportsite/pull/53
[sportsite-release]: https://github.com/assurrussa/sportsite/tree/v0.0.63
[webkordon]: https://github.com/assurrussa/webkordon/pull/72
