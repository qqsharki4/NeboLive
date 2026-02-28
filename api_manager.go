package nebulive

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type AuthMode string

const (
	AuthNebo   AuthMode = "nebo"
	AuthNone   AuthMode = "none"
	AuthBearer AuthMode = "bearer"
)

type APIError struct {
	StatusCode int
	Message    string
	Body       any
}

func (e *APIError) Error() string {
	return fmt.Sprintf("APIError(status=%d, message=%s)", e.StatusCode, e.Message)
}

type NeboLiveApiManager struct {
	Token      string
	Code       string
	BaseURL    string
	HTTPClient *http.Client
}

func NewNeboLiveApiManager(baseURL, token, code string) *NeboLiveApiManager {
	resolvedBaseURL := strings.TrimSpace(baseURL)
	if resolvedBaseURL == "" {
		resolvedBaseURL = "https://nebo.live"
	}
	return &NeboLiveApiManager{
		Token:      token,
		Code:       code,
		BaseURL:    strings.TrimRight(resolvedBaseURL, "/"),
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (m *NeboLiveApiManager) buildPath(suffix string) string {
	if !strings.HasPrefix(suffix, "/") {
		suffix = "/" + suffix
	}
	return "/api/v2" + suffix
}

func (m *NeboLiveApiManager) neboAuthQuery() (map[string]string, error) {
	if strings.TrimSpace(m.Code) == "" {
		return nil, fmt.Errorf("code is required for Nebo auth")
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	h := sha1.Sum([]byte(ts + m.Code))
	digest := hex.EncodeToString(h[:])
	return map[string]string{
		"time": ts,
		"hash": digest[5:16],
	}, nil
}

func (m *NeboLiveApiManager) doRequest(
	ctx context.Context,
	method string,
	path string,
	query map[string]string,
	body any,
	authMode AuthMode,
	bearerToken string,
) ([]byte, error) {
	if m.HTTPClient == nil {
		m.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	}

	u, err := url.Parse(strings.TrimRight(m.BaseURL, "/") + path)
	if err != nil {
		return nil, err
	}

	q := u.Query()
	for k, v := range query {
		q.Set(k, v)
	}

	methodUpper := strings.ToUpper(method)
	headers := map[string]string{
		"Accept": "application/json",
	}

	switch authMode {
	case AuthNebo:
		if strings.TrimSpace(m.Token) == "" {
			return nil, fmt.Errorf("token is required for Nebo auth")
		}
		headers["X-Auth-Nebo"] = m.Token
		if methodUpper == http.MethodGet || methodUpper == http.MethodPut || methodUpper == http.MethodPost {
			authQuery, authErr := m.neboAuthQuery()
			if authErr != nil {
				return nil, authErr
			}
			for k, v := range authQuery {
				q.Set(k, v)
			}
		}
	case AuthBearer:
		if strings.TrimSpace(bearerToken) == "" {
			return nil, fmt.Errorf("bearer token is required for bearer auth")
		}
		headers["Authorization"] = "Bearer " + bearerToken
	case AuthNone:
	default:
		return nil, fmt.Errorf("unsupported auth mode: %s", authMode)
	}

	u.RawQuery = q.Encode()

	var bodyReader io.Reader
	if body != nil {
		payload, marshalErr := json.Marshal(body)
		if marshalErr != nil {
			return nil, marshalErr
		}
		bodyReader = bytes.NewReader(payload)
		headers["Content-Type"] = "application/json"
	}

	req, err := http.NewRequestWithContext(ctx, methodUpper, u.String(), bodyReader)
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := m.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode >= 400 {
		var bodyAny any
		if len(raw) > 0 {
			if unmarshalErr := json.Unmarshal(raw, &bodyAny); unmarshalErr != nil {
				bodyAny = string(raw)
			}
		}
		return nil, &APIError{
			StatusCode: resp.StatusCode,
			Message:    resp.Status,
			Body:       bodyAny,
		}
	}

	if len(raw) == 0 {
		return nil, nil
	}

	return raw, nil
}

func decodeJSON[T any](raw []byte) (T, error) {
	var out T
	if len(raw) == 0 {
		return out, nil
	}
	err := json.Unmarshal(raw, &out)
	return out, err
}

func (m *NeboLiveApiManager) GetCities(ctx context.Context) ([]map[string]any, error) {
	raw, err := m.doRequest(ctx, http.MethodGet, m.buildPath("/cities"), nil, nil, AuthNebo, "")
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]map[string]any](raw)
}

func (m *NeboLiveApiManager) GetCitySensors(ctx context.Context, citySlug string) ([]map[string]any, error) {
	raw, err := m.doRequest(ctx, http.MethodGet, m.buildPath("/cities/"+citySlug), nil, nil, AuthNebo, "")
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]map[string]any](raw)
}

func (m *NeboLiveApiManager) GetCityWeather(ctx context.Context, citySlug string) (map[string]any, error) {
	raw, err := m.doRequest(ctx, http.MethodGet, m.buildPath("/cities/"+citySlug+"/weather"), nil, nil, AuthNebo, "")
	if err != nil {
		return nil, err
	}
	return decodeJSON[map[string]any](raw)
}

func (m *NeboLiveApiManager) GetSensor(ctx context.Context, sensorSlug string) (map[string]any, error) {
	raw, err := m.doRequest(ctx, http.MethodGet, m.buildPath("/sensors/"+sensorSlug), nil, nil, AuthNebo, "")
	if err != nil {
		return nil, err
	}
	return decodeJSON[map[string]any](raw)
}

func (m *NeboLiveApiManager) PutSensorMeasurement(ctx context.Context, sensorSlug string, value map[string]any) (map[string]any, error) {
	body := map[string]any{"value": value}
	raw, err := m.doRequest(ctx, http.MethodPut, m.buildPath("/sensors/"+sensorSlug), nil, body, AuthNebo, "")
	if err != nil {
		return nil, err
	}
	return decodeJSON[map[string]any](raw)
}

func (m *NeboLiveApiManager) GetSensorMinute(ctx context.Context, sensorSlug string) ([]map[string]any, error) {
	raw, err := m.doRequest(ctx, http.MethodGet, m.buildPath("/sensors/"+sensorSlug+"/minute"), nil, nil, AuthNebo, "")
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]map[string]any](raw)
}

func (m *NeboLiveApiManager) GetSensorDaily(ctx context.Context, sensorSlug string) ([]map[string]any, error) {
	raw, err := m.doRequest(ctx, http.MethodGet, m.buildPath("/sensors/"+sensorSlug+"/daily"), nil, nil, AuthNebo, "")
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]map[string]any](raw)
}

func (m *NeboLiveApiManager) GetSensorWeather(ctx context.Context, sensorSlug string) (map[string]any, error) {
	raw, err := m.doRequest(ctx, http.MethodGet, m.buildPath("/sensors/"+sensorSlug+"/weather"), nil, nil, AuthNebo, "")
	if err != nil {
		return nil, err
	}
	return decodeJSON[map[string]any](raw)
}

func (m *NeboLiveApiManager) ActivateSensor(
	ctx context.Context,
	serial string,
	lat float64,
	lon float64,
	pressure *float64,
	temperature *float64,
) (map[string]any, error) {
	body := map[string]any{
		"serial": serial,
		"lat":    lat,
		"lon":    lon,
	}
	if pressure != nil {
		body["pressure"] = *pressure
	}
	if temperature != nil {
		body["temperature"] = *temperature
	}
	raw, err := m.doRequest(ctx, http.MethodPost, m.buildPath("/sensors/activate"), nil, body, AuthNebo, "")
	if err != nil {
		return nil, err
	}
	return decodeJSON[map[string]any](raw)
}

func (m *NeboLiveApiManager) CreateClient(ctx context.Context, telegram *int64, firebase *int64) (map[string]any, error) {
	if telegram == nil && firebase == nil {
		return nil, fmt.Errorf("at least one of telegram or firebase must be provided")
	}
	client := map[string]any{}
	if telegram != nil {
		client["telegram"] = *telegram
	}
	if firebase != nil {
		client["firebase"] = *firebase
	}
	body := map[string]any{"client": client}
	raw, err := m.doRequest(ctx, http.MethodPost, m.buildPath("/clients"), nil, body, AuthNone, "")
	if err != nil {
		return nil, err
	}
	return decodeJSON[map[string]any](raw)
}

func (m *NeboLiveApiManager) DeleteClient(ctx context.Context, slug string) error {
	_, err := m.doRequest(ctx, http.MethodDelete, m.buildPath("/clients/"+slug), nil, nil, AuthNone, "")
	return err
}

func (m *NeboLiveApiManager) ListClientNotifications(ctx context.Context, slug string, fallbackTypoEndpoint bool) ([]map[string]any, error) {
	raw, err := m.doRequest(ctx, http.MethodGet, m.buildPath("/clients/"+slug+"/notifications"), nil, nil, AuthNone, "")
	if err == nil {
		return decodeJSON[[]map[string]any](raw)
	}
	if !fallbackTypoEndpoint {
		return nil, err
	}
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.StatusCode != http.StatusNotFound {
		return nil, err
	}
	raw, err = m.doRequest(ctx, http.MethodGet, m.buildPath("/clients/"+slug+"/noifications"), nil, nil, AuthNone, "")
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]map[string]any](raw)
}

func (m *NeboLiveApiManager) CreateClientNotification(
	ctx context.Context,
	slug string,
	notableID string,
	notableType string,
	limit int,
) (map[string]any, error) {
	if notableType != "Sensor" && notableType != "City" {
		return nil, fmt.Errorf("notableType must be Sensor or City")
	}
	body := map[string]any{
		"notification": map[string]any{
			"notable_id":   notableID,
			"notable_type": notableType,
			"limit":        limit,
		},
	}
	raw, err := m.doRequest(ctx, http.MethodPost, m.buildPath("/clients/"+slug+"/notifications"), nil, body, AuthNone, "")
	if err != nil {
		return nil, err
	}
	return decodeJSON[map[string]any](raw)
}

func (m *NeboLiveApiManager) DeleteClientNotification(ctx context.Context, clientSlug, notificationSlug string) error {
	_, err := m.doRequest(ctx, http.MethodDelete, m.buildPath("/clients/"+clientSlug+"/notifications/"+notificationSlug), nil, nil, AuthNone, "")
	return err
}

func (m *NeboLiveApiManager) GetFavorites(ctx context.Context, bearerToken string) (map[string]any, error) {
	raw, err := m.doRequest(ctx, http.MethodGet, m.buildPath("/favorites"), nil, nil, AuthBearer, bearerToken)
	if err != nil {
		return nil, err
	}
	return decodeJSON[map[string]any](raw)
}

func (m *NeboLiveApiManager) PostFavorites(ctx context.Context, bearerToken string, data []map[string]any) (map[string]any, error) {
	body := map[string]any{"data": data}
	raw, err := m.doRequest(ctx, http.MethodPost, m.buildPath("/favorites"), nil, body, AuthBearer, bearerToken)
	if err != nil {
		return nil, err
	}
	return decodeJSON[map[string]any](raw)
}
