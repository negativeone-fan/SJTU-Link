package control

import (
	"github.com/wsm25/swan/wire"
	"github.com/wsm25/swan/wire/payload"
	"testing"
)

func TestRequireSignature(t *testing.T) {
	if signedGateway(nil) || signedGateway(&payload.Auth{Method: wire.AuthSharedKeyMIC}) || signedGateway(&payload.Auth{Method: wire.AuthRsaDigitalSignature}) || !signedGateway(&payload.Auth{Method: wire.AuthDigitalSignature}) {
		t.Fatal("unexpected initial authentication policy")
	}
}
