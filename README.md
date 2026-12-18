# kandev-plugin-releases

Плагин BLAGODEV для сквозного контроля релизов ядра (`coopenomics/mono`) и приложений каталога (`@voskhod/*`) по контурам `dev` / `testnet` / `prod`.

## Возможности

- **Матрица версий (`/releases`):** светофор (`green` / `yellow` / `red` / `blue`) по каждому приложению и ядру `mono`.
- **Устранение молчаливых падений:**
  1. Проверка зависимостей `mono -dev` в `package.json` (`dev` и `main`).
  2. Статус последнего `release.yml` в Gitea Actions и сверка версии ветки Git с публичной витриной каталога (`/v1/showcase`).
  3. Индикация заявок в очереди модерации (`moderation_pending`).
  4. Сверка веток `mono` с воротами `blackbox` и живыми `/version` эталонных узлов (`лк.цифровой-кооператив.рф`, `testnet.coopenomics.world`).
- **Контекст для агентов:** запуск агента BLAGODEV в 1 клик с полным снимком проблемы + MCP-инструменты `releases_get_matrix` и `releases_get_item`.
- **Метрики Prometheus:** атомарная запись `.prom`-файла для `node_exporter` textfile collector → правила Alertmanager → тревожная комната Matrix и Telegram.
