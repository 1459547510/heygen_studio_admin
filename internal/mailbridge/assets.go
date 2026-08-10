package mailbridge

import "embed"

// Assets contains the local mail.com transport and the dependency-free Node bridge.
// The runtime materializes these files under data/ so D:\project\mail-get-code is not
// required after the application is built.
//
//go:embed assets/bridge.js assets/src/mailcom/client.js assets/src/utils.js
var Assets embed.FS
