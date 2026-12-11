package nightscout

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/blutz1982/go-nsexporter-libreview/pkg/rest"
)

const (
	// Kind
	Insulin = "insulin"
	Carbs   = "carbs"
	Sgv     = "sgv"

	DefaultMaxSVG      = 400
	DefaultMinSVG      = 40
	MaxEnties          = 131072
	versionedAPIPathV1 = "api/v1"
	versionedAPIPathV2 = "api/v2"
)

var contentConfig = rest.ClientContentConfig{
	AcceptContentTypes: "application/json",
	ContentType:        "application/json",
}

type ListOptions struct {
	Kind     string
	DateFrom time.Time
	DateTo   time.Time
	Count    int
}

type Client interface {
	RESTClient() rest.Interface
	GlucoseGetter
	TreatmentsGetter
	DeviceGetter
	ProfileGetter
}

type nightscout struct {
	restClient rest.Interface
}

type TokenResponse struct {
	Token            string     `json:"token"`
	Sub              string     `json:"sub"`
	PermissionGroups [][]string `json:"permissionGroups"`
	Iat              int        `json:"iat"`
	Exp              int        `json:"exp"`
}

type NightscoutError struct {
	Err  error
	Info string
}

func (nsErr *NightscoutError) Error() string {
	return fmt.Sprintf("nightscout client: %s: %v", nsErr.Info, nsErr.Err)
}

func NewNightscoutError(err error, info string) error {
	return &NightscoutError{
		Err:  err,
		Info: info,
	}
}

// NewJWTToken requests a Nightscout JWT token. The timeout bounds the HTTP
// request; values <= 0 use the package default (60s).
func NewJWTToken(ctx context.Context, baseUrl string, urlToken string, timeout time.Duration) (string, error) {
	u, err := url.Parse(baseUrl)
	if err != nil {
		return "", err
	}

	tokenResp := new(TokenResponse)

	err = rest.NewRESTClient(u, versionedAPIPathV2, contentConfig, newHTTPClient(nil, timeout)).
		Get().
		Resource("authorization/request").
		Name(urlToken).
		Do(ctx).
		Into(tokenResp)
	if err != nil {
		return "", NewNightscoutError(err, "auth error: cannot retrieve JWT token")
	}

	return tokenResp.Token, nil
}

// defaultHTTPTimeout bounds every Nightscout request when the caller does not
// provide a timeout.
const defaultHTTPTimeout = 60 * time.Second

// httpTimeoutOrDefault returns timeout when it is positive and the package
// default otherwise.
func httpTimeoutOrDefault(timeout time.Duration) time.Duration {
	if timeout <= 0 {
		return defaultHTTPTimeout
	}
	return timeout
}

// defaultTransport returns a transport usable for a dedicated http.Client.
// It clones http.DefaultTransport when possible and falls back to it otherwise,
// so a custom DefaultTransport does not cause a panic.
func defaultTransport() http.RoundTripper {
	if transport, ok := http.DefaultTransport.(*http.Transport); ok {
		return transport.Clone()
	}
	return http.DefaultTransport
}

// newHTTPClient returns a client with its own transport. It must not modify
// http.DefaultClient: the same process is also used to talk to LibreView and
// Nightscout auth headers must not leak into other requests.
func newHTTPClient(rt http.RoundTripper, timeout time.Duration) *http.Client {
	if rt == nil {
		rt = defaultTransport()
	}
	return &http.Client{Transport: rt, Timeout: httpTimeoutOrDefault(timeout)}
}

// NewWithJWTToken returns a Nightscout client authenticated with a JWT token.
// The timeout bounds HTTP requests; values <= 0 use the package default (60s).
func NewWithJWTToken(baseUrl, JWTToken string, timeout time.Duration) (Client, error) {

	u, err := url.Parse(baseUrl)
	if err != nil {
		return nil, err
	}

	client := newHTTPClient(rest.NewBearerAuthRoundTripper(JWTToken, defaultTransport()), timeout)

	return &nightscout{
		restClient: rest.NewRESTClient(u, versionedAPIPathV1, contentConfig, client),
	}, nil
}

// NewWithAPISecret returns a Nightscout client authenticated with an
// api-secret header. The timeout bounds HTTP requests; values <= 0 use the
// package default (60s).
func NewWithAPISecret(baseUrl, apiSecret string, timeout time.Duration) (Client, error) {

	u, err := url.Parse(baseUrl)
	if err != nil {
		return nil, err
	}

	client := newHTTPClient(rest.NewAPISecretAuthRoundTripper(apiSecret, defaultTransport()), timeout)

	return &nightscout{
		restClient: rest.NewRESTClient(u, versionedAPIPathV1, contentConfig, client),
	}, nil
}

// New returns an anonymous Nightscout client. The timeout bounds HTTP
// requests; values <= 0 use the package default (60s).
func New(baseUrl string, timeout time.Duration) (Client, error) {

	u, err := url.Parse(baseUrl)
	if err != nil {
		return nil, err
	}

	return &nightscout{
		restClient: rest.NewRESTClient(u, versionedAPIPathV1, contentConfig, newHTTPClient(nil, timeout)),
	}, nil
}

func (ns *nightscout) RESTClient() rest.Interface {
	if ns == nil {
		return nil
	}
	return ns.restClient
}

func (ns *nightscout) Treatments() TreatmentInterface {
	return newTreatments(ns)
}

func (ns *nightscout) Glucose() GlucoseInterface {
	return newGlucose(ns)
}

func (ns *nightscout) DeviceStatus() DeviceInterface {
	return newDevice(ns)
}

func (ns *nightscout) Profiles() ProfileInterface {
	return newProfile(ns)
}
