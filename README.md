# Nebo Live API Managers

Основано на:
`https://nebo.live/docs/v2/index.html`

---

## Python

### Инициализация

```python
from api_manager import NeboLiveApiManager

api = NeboLiveApiManager(
    "YOUR_TOKEN",
    "YOUR_CODE",
    "https://nebo.live",
)
```

Параметры конструктора:

- `token: str | None`
- `code: str | None`
- `base_url: str = "https://nebo.live"`
- `timeout: float = 30.0`
- `client: httpx.AsyncClient | None = None`

Параметры в `.env`:

```env
NEBO_BASE_URL=https://nebo.live
NEBO_TOKEN=your_token
NEBO_CODE=your_code
```

### Использование

```python
import asyncio
from api_manager import NeboLiveApiManager


async def main() -> None:
    async with NeboLiveApiManager(
        "YOUR_TOKEN",
        "YOUR_CODE",
        "https://nebo.live",
    ) as api:
        cities = await api.get_cities()
        print(len(cities))


asyncio.run(main())
```

### Доступные методы

Nebo auth:

- `get_cities()`
- `get_city_sensors(city_slug)`
- `get_city_weather(city_slug)`
- `get_sensor(sensor_slug)`
- `put_sensor_measurement(sensor_slug, value)`
- `get_sensor_minute(sensor_slug)`
- `get_sensor_daily(sensor_slug)`
- `get_sensor_weather(sensor_slug)`
- `activate_sensor(serial, lat, lon, pressure=None, temperature=None)`

Без Nebo auth (clients/notifications):

- `create_client(telegram=None, firebase=None)`
- `delete_client(slug)`
- `list_client_notifications(slug, fallback_typo_endpoint=True)`
- `create_client_notification(slug, notable_id, notable_type, limit)`
- `delete_client_notification(client_slug, notification_slug)`

Bearer auth:

- `get_favorites(bearer_token)`
- `post_favorites(bearer_token, data)`

---

## Go

### Инициализация

```go
package main

import (
    "context"
    "fmt"
    "time"

    "your-module/nebulive"
)

func main() {
    api := nebulive.NewNeboLiveApiManager(
        "https://nebo.live",
        "YOUR_TOKEN",
        "YOUR_CODE",
    )

    ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancel()

    cities, err := api.GetCities(ctx)
    if err != nil {
        panic(err)
    }
    fmt.Println(len(cities))
}
```

Параметры конструктора:

- `baseURL string`
- `token string`
- `code string`

### Доступные методы

Nebo auth:

- `GetCities(ctx)`
- `GetCitySensors(ctx, citySlug)`
- `GetCityWeather(ctx, citySlug)`
- `GetSensor(ctx, sensorSlug)`
- `PutSensorMeasurement(ctx, sensorSlug, value)`
- `GetSensorMinute(ctx, sensorSlug)`
- `GetSensorDaily(ctx, sensorSlug)`
- `GetSensorWeather(ctx, sensorSlug)`
- `ActivateSensor(ctx, serial, lat, lon, pressure, temperature)`

Без Nebo auth (clients/notifications):

- `CreateClient(ctx, telegram, firebase)`
- `DeleteClient(ctx, slug)`
- `ListClientNotifications(ctx, slug, fallbackTypoEndpoint)`
- `CreateClientNotification(ctx, slug, notableID, notableType, limit)`
- `DeleteClientNotification(ctx, clientSlug, notificationSlug)`

Bearer auth:

- `GetFavorites(ctx, bearerToken)`
- `PostFavorites(ctx, bearerToken, data)`

---

## Важные ограничения API

- `PUT /sensors/{slug}` требует для использования наличие датчика. У меня его нет, так что ловлю `418`.
- `POST /sensors/activate` вернёт `400`, если датчик не зарегистрирован администрацией.
- `/favorites` требует OAuth Bearer token; Nebo `token/code` для этого раздела не подходят.
