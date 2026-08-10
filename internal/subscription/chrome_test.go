package subscription

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
)

func TestChrome151ProtocolEnumsAreSupported(t *testing.T) {
	var addressSpace network.IPAddressSpace
	if err := json.Unmarshal([]byte(`"Loopback"`), &addressSpace); err != nil {
		t.Fatalf("parse Chrome 151 IP address space: %v", err)
	}
	if addressSpace != network.IPAddressSpaceLoopback {
		t.Fatalf("unexpected IP address space: %q", addressSpace)
	}

	var navigationReason page.ClientNavigationReason
	if err := json.Unmarshal([]byte(`"initialFrameNavigation"`), &navigationReason); err != nil {
		t.Fatalf("parse Chrome 151 navigation reason: %v", err)
	}
	if navigationReason != page.ClientNavigationReasonInitialFrameNavigation {
		t.Fatalf("unexpected navigation reason: %q", navigationReason)
	}
}

func TestChromeFlowCapturesBearerOnlyAfterMagicLink(t *testing.T) {
	flow := &chromeFlow{}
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

func TestChromeFlowCapturesBearerFromExtraInfo(t *testing.T) {
	for _, extraFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("extra_first_%t", extraFirst), func(t *testing.T) {
			flow := &chromeFlow{captureToken: true}
			request := &network.EventRequestWillBeSent{
				RequestID: "request-1",
				Request:   &network.Request{URL: "https://api2.heygen.com/v1/space/usage.report"},
			}
			extra := &network.EventRequestWillBeSentExtraInfo{
				RequestID: "request-1",
				Headers:   network.Headers{"Authorization": "Bearer extra-info-token"},
			}
			if extraFirst {
				flow.listen(extra)
				flow.listen(request)
			} else {
				flow.listen(request)
				flow.listen(extra)
			}
			if flow.accessToken != "extra-info-token" {
				t.Fatalf("unexpected captured bearer: %q", flow.accessToken)
			}
		})
	}
}

func TestChromeFlowIgnoresExtraInfoForUntrustedRequest(t *testing.T) {
	flow := &chromeFlow{captureToken: true}
	flow.listen(&network.EventRequestWillBeSentExtraInfo{
		RequestID: "request-1",
		Headers:   network.Headers{"Authorization": "Bearer third-party-token"},
	})
	flow.listen(&network.EventRequestWillBeSent{
		RequestID: "request-1",
		Request:   &network.Request{URL: "https://example.com/api2.heygen.com/collect"},
	})
	if flow.accessToken != "" {
		t.Fatalf("captured untrusted bearer: %q", flow.accessToken)
	}
}
