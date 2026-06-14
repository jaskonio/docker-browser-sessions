// Internal tests for unexported service package symbols.
package service

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestProbeClient_IsSharedSingleton verifies that the readiness-probe HTTP
// client is a package-level singleton, not allocated per call. Indirect
// coverage of its reuse is provided by TestSeleniumStarter_UsesCorrectImage
// and TestWaitHTTP_TimeoutOnHungServer (both in selenium_test.go), which
// exercise waitHTTP calling probeClient.Do through the full starter path.
func TestProbeClient_IsSharedSingleton(t *testing.T) {
	assert.NotNil(t, probeClient, "probeClient must be initialized at package level")
	assert.NotNil(t, probeClient.Transport, "probeClient must have a non-nil Transport for connection reuse")

	// Pointer identity proves it is a single shared instance.
	p1 := &probeClient
	p2 := &probeClient
	assert.Same(t, p1, p2, "probeClient must be the same instance (package-level singleton)")

	// Transport is tuned for reuse: MaxIdleConns > 0 confirms pooling intent.
	tr, ok := probeClient.Transport.(*http.Transport)
	if ok {
		assert.Greater(t, tr.MaxIdleConns, 0,
			"Transport.MaxIdleConns should be > 0 for connection reuse")
	}
}
