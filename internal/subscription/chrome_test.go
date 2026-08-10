package subscription

import (
	"testing"

	"github.com/chromedp/cdproto/network"
)

func TestChromeFlowCapturesBearerOnlyAfterMagicLink(t *testing.T) {
	flow := &chromeFlow{tokenReady: make(chan struct{}, 1)}
	event := &network.EventRequestWillBeSent{Request: &network.Request{
		URL:     "https://api2.heygen.com/v1/space/usage.report",
		Headers: network.Headers{"Authorization": "Bearer authenticated-token"},
	}}

	flow.listen(event)
	if flow.accessToken != "" {
		t.Fatal("registration-stage bearer must not be captured")
	}

	flow.captureToken = true
	flow.listen(event)
	if flow.accessToken != "authenticated-token" {
		t.Fatalf("unexpected captured bearer: %q", flow.accessToken)
	}
}
