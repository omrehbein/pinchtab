package authn

import "net/http"

func RequestIsHTTPS(r *http.Request, trustProxy bool) bool {
	return RequestScheme(r, trustProxy) == "https"
}
