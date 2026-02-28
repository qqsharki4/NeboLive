from __future__ import annotations

import hashlib
import time
from dataclasses import dataclass
from typing import Any, Dict, List, Literal, Optional

import httpx


AuthMode = Literal["nebo", "none", "bearer"]


@dataclass
class NeboApiError(Exception):
    status_code: int
    message: str
    body: Any = None

    def __str__(self) -> str:
        return f"NeboApiError(status={self.status_code}, message={self.message})"


class NeboLiveApiManager:
    def __init__(
        self,
        token: Optional[str] = None,
        code: Optional[str] = None,
        base_url: str = "https://nebo.live",
        *,
        timeout: float = 30.0,
        client: Optional[httpx.AsyncClient] = None,
    ) -> None:
        self.token = token
        self.code = code
        self.base_url = base_url.rstrip("/")
        self.timeout = timeout
        self._external_client = client
        self._client: Optional[httpx.AsyncClient] = client

    async def __aenter__(self) -> "NeboLiveApiManager":
        if self._client is None:
            self._client = httpx.AsyncClient(timeout=self.timeout)
        return self

    async def __aexit__(self, exc_type, exc, tb) -> None:
        await self.aclose()

    async def aclose(self) -> None:
        if self._client is not None and self._external_client is None:
            await self._client.aclose()
            self._client = None

    async def _get_client(self) -> httpx.AsyncClient:
        if self._client is None:
            self._client = httpx.AsyncClient(timeout=self.timeout)
        return self._client

    def _build_path(self, suffix: str) -> str:
        suffix = suffix if suffix.startswith("/") else f"/{suffix}"
        return f"/api/v2{suffix}"

    def _nebo_auth_query(self) -> Dict[str, str]:
        if not self.code:
            raise ValueError("`code` is required for Nebo auth")
        ts = int(time.time())
        digest = hashlib.sha1(f"{ts}{self.code}".encode("utf-8")).hexdigest()
        return {"time": str(ts), "hash": digest[5:16]}

    async def _request(
        self,
        method: str,
        path: str,
        *,
        query: Optional[Dict[str, Any]] = None,
        json_body: Optional[Dict[str, Any]] = None,
        auth_mode: AuthMode = "nebo",
        bearer_token: Optional[str] = None,
    ) -> Any:
        headers: Dict[str, str] = {"Accept": "application/json"}
        params: Dict[str, Any] = dict(query or {})

        if auth_mode == "nebo":
            if not self.token:
                raise ValueError("`token` is required for Nebo auth")
            headers["X-Auth-Nebo"] = self.token
            if method.upper() in {"GET", "PUT", "POST"}:
                params.update(self._nebo_auth_query())
        elif auth_mode == "bearer":
            if not bearer_token:
                raise ValueError("`bearer_token` is required for bearer auth")
            headers["Authorization"] = f"Bearer {bearer_token}"

        client = await self._get_client()

        try:
            response = await client.request(
                method=method.upper(),
                url=f"{self.base_url}{path}",
                params=params,
                json=json_body,
                headers=headers,
            )
            response.raise_for_status()
        except httpx.HTTPStatusError as e:
            parsed_body: Any = None
            if e.response.content:
                try:
                    parsed_body = e.response.json()
                except ValueError:
                    parsed_body = e.response.text
            raise NeboApiError(
                status_code=e.response.status_code,
                message=e.response.reason_phrase,
                body=parsed_body,
            ) from e
        except httpx.RequestError as e:
            raise NeboApiError(status_code=0, message=str(e), body=None) from e

        if not response.content:
            return None

        content_type = response.headers.get("content-type", "").lower()
        if "application/json" in content_type:
            try:
                return response.json()
            except ValueError:
                return response.text
        return response.text

    async def get_cities(self) -> List[Dict[str, Any]]:
        return await self._request("GET", self._build_path("/cities"), auth_mode="nebo")

    async def get_city_sensors(self, city_slug: str) -> List[Dict[str, Any]]:
        return await self._request(
            "GET", self._build_path(f"/cities/{city_slug}"), auth_mode="nebo"
        )

    async def get_city_weather(self, city_slug: str) -> Dict[str, Any]:
        return await self._request(
            "GET", self._build_path(f"/cities/{city_slug}/weather"), auth_mode="nebo"
        )

    async def get_sensor(self, sensor_slug: str) -> Dict[str, Any]:
        return await self._request(
            "GET", self._build_path(f"/sensors/{sensor_slug}"), auth_mode="nebo"
        )

    async def put_sensor_measurement(
        self, sensor_slug: str, value: Dict[str, Any]
    ) -> Dict[str, Any]:
        return await self._request(
            "PUT",
            self._build_path(f"/sensors/{sensor_slug}"),
            json_body={"value": value},
            auth_mode="nebo",
        )

    async def get_sensor_minute(self, sensor_slug: str) -> List[Dict[str, Any]]:
        return await self._request(
            "GET", self._build_path(f"/sensors/{sensor_slug}/minute"), auth_mode="nebo"
        )

    async def get_sensor_daily(self, sensor_slug: str) -> List[Dict[str, Any]]:
        return await self._request(
            "GET", self._build_path(f"/sensors/{sensor_slug}/daily"), auth_mode="nebo"
        )

    async def get_sensor_weather(self, sensor_slug: str) -> Dict[str, Any]:
        return await self._request(
            "GET", self._build_path(f"/sensors/{sensor_slug}/weather"), auth_mode="nebo"
        )

    async def activate_sensor(
        self,
        *,
        serial: str,
        lat: float,
        lon: float,
        pressure: Optional[float] = None,
        temperature: Optional[float] = None,
    ) -> Dict[str, Any]:
        payload: Dict[str, Any] = {"serial": serial, "lat": lat, "lon": lon}
        if pressure is not None:
            payload["pressure"] = pressure
        if temperature is not None:
            payload["temperature"] = temperature
        return await self._request(
            "POST",
            self._build_path("/sensors/activate"),
            json_body=payload,
            auth_mode="nebo",
        )

    async def create_client(
        self,
        *,
        telegram: Optional[int] = None,
        firebase: Optional[int] = None,
    ) -> Dict[str, Any]:
        if telegram is None and firebase is None:
            raise ValueError(
                "At least one of `telegram` or `firebase` must be provided"
            )
        client_payload: Dict[str, Any] = {}
        if telegram is not None:
            client_payload["telegram"] = telegram
        if firebase is not None:
            client_payload["firebase"] = firebase
        return await self._request(
            "POST",
            self._build_path("/clients"),
            json_body={"client": client_payload},
            auth_mode="none",
        )

    async def delete_client(self, slug: str) -> None:
        await self._request(
            "DELETE", self._build_path(f"/clients/{slug}"), auth_mode="none"
        )

    async def list_client_notifications(
        self, slug: str, *, fallback_typo_endpoint: bool = True
    ) -> List[Dict[str, Any]]:
        try:
            return await self._request(
                "GET",
                self._build_path(f"/clients/{slug}/notifications"),
                auth_mode="none",
            )
        except NeboApiError as e:
            if fallback_typo_endpoint and e.status_code == 404:
                return await self._request(
                    "GET",
                    self._build_path(f"/clients/{slug}/noifications"),
                    auth_mode="none",
                )
            raise

    async def create_client_notification(
        self,
        slug: str,
        *,
        notable_id: str,
        notable_type: Literal["Sensor", "City"],
        limit: int,
    ) -> Dict[str, Any]:
        payload = {
            "notification": {
                "notable_id": notable_id,
                "notable_type": notable_type,
                "limit": limit,
            }
        }
        return await self._request(
            "POST",
            self._build_path(f"/clients/{slug}/notifications"),
            json_body=payload,
            auth_mode="none",
        )

    async def delete_client_notification(
        self, client_slug: str, notification_slug: str
    ) -> None:
        await self._request(
            "DELETE",
            self._build_path(
                f"/clients/{client_slug}/notifications/{notification_slug}"
            ),
            auth_mode="none",
        )

    async def get_favorites(self, *, bearer_token: str) -> Dict[str, Any]:
        return await self._request(
            "GET",
            self._build_path("/favorites"),
            auth_mode="bearer",
            bearer_token=bearer_token,
        )

    async def post_favorites(
        self, *, bearer_token: str, data: List[Dict[str, Any]]
    ) -> Dict[str, Any]:
        return await self._request(
            "POST",
            self._build_path("/favorites"),
            json_body={"data": data},
            auth_mode="bearer",
            bearer_token=bearer_token,
        )
