package client

import (
	"context"
	"errors"
	"net"
	"strings"
	"syscall/js"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// PasskeyBlocker says why the page cannot use passkeys, or "" when it can,
// as the web client's passkeyBlocker: they need a secure context, https or
// http on localhost, and WebAuthn takes no IP address as the site.
func PasskeyBlocker() string {
	w := js.Global()
	loc := w.Get("location")
	host := loc.Get("hostname").String()
	pkc := w.Get("PublicKeyCredential")
	switch {
	case host == "127.0.0.1" || host == "[::1]":
		port := loc.Get("port").String()
		if port != "" {
			port = ":" + port
		}
		return "passkey 不能绑定在 IP 地址上，请改用 " + loc.Get("protocol").String() + "//localhost" + port + " 打开。"
	case net.ParseIP(host) != nil || strings.HasPrefix(host, "["):
		return "passkey 不能绑定在 IP 地址上，请通过域名打开（如 Tailscale 的 MagicDNS 名称）。"
	case !w.Get("isSecureContext").Bool():
		return "passkey 需要 https 连接（本机可用 http://localhost）。"
	case pkc.IsUndefined():
		return "这个浏览器不支持 passkey。"
	// The JSON helpers came with Safari 18.4 and Chrome 132.
	case pkc.Get("parseCreationOptionsFromJSON").IsUndefined() || pkc.Get("parseRequestOptionsFromJSON").IsUndefined() ||
		pkc.Get("prototype").Get("toJSON").IsUndefined():
		return "这个浏览器版本过旧，不支持 passkey，请升级到 Safari 18.4、Chrome 132 或更新的版本。"
	}
	return ""
}

// DeviceTitle is a name for this browser the owner recognizes, like
// "Chrome · macOS", as the web client's guessDeviceTitle.
func DeviceTitle() string {
	ua := js.Global().Get("navigator").Get("userAgent").String()
	first := func(names ...string) string {
		for i := 0; i < len(names); i += 2 {
			if strings.Contains(ua, names[i]) {
				return names[i+1]
			}
		}
		return ""
	}
	browser := first("Edg/", "Edge", "Chrome/", "Chrome", "Firefox/", "Firefox", "Safari/", "Safari")
	if browser == "" {
		browser = "浏览器"
	}
	if os := first("iPhone", "iOS", "iPad", "iOS", "Android", "Android", "Mac OS X", "macOS", "Windows", "Windows", "Linux", "Linux"); os != "" {
		return browser + " · " + os
	}
	return browser
}

// PasskeyLogin signs the browser in to the hub at its origin with a passkey
// it paired with; the hub's response sets its cookie.
func PasskeyLogin(ctx context.Context) error {
	auth := authService()
	start, err := auth.StartLogin(ctx, &hubv1.StartLoginRequest{
		Credential: &hubv1.StartLoginRequest_Passkey{Passkey: &hubv1.PasskeyCredential{}},
	})
	if err != nil {
		return err
	}
	assertion, err := passkey("get", "parseRequestOptionsFromJSON", start.GetPasskeyRequestOptions(), "没有选择 passkey")
	if err != nil {
		return err
	}
	_, err = auth.FinishLogin(ctx, &hubv1.FinishLoginRequest{
		Login: start.Login,
		Proof: &hubv1.FinishLoginRequest_PasskeyAssertion{PasskeyAssertion: assertion},
	})
	return err
}

// PasskeyPair pairs the browser, under title, with the hub at its origin by
// a passkey it creates for it, and waits for the owner. code gets the
// pairing's code as it starts, and again with proven once the passkey
// checked. It returns how the pairing ended; approved, the hub's response
// set the browser's cookie.
func PasskeyPair(ctx context.Context, title string, code func(code string, proven bool)) (hubv1.PairingState, error) {
	auth := authService()
	start, err := auth.StartPairing(ctx, &hubv1.StartPairingRequest{
		Title:      title,
		Credential: &hubv1.StartPairingRequest_Passkey{Passkey: &hubv1.PasskeyCredential{}},
	})
	if err != nil {
		return 0, err
	}
	code(start.Code, false)
	credential, err := passkey("create", "parseCreationOptionsFromJSON", start.GetPasskeyCreationOptions(), "没有创建 passkey")
	if err != nil {
		return 0, err
	}
	if _, err := auth.FinishPairing(ctx, &hubv1.FinishPairingRequest{
		Pairing: start.Pairing,
		Proof:   &hubv1.FinishPairingRequest_PasskeyCredential{PasskeyCredential: credential},
	}); err != nil {
		return 0, err
	}
	code(start.Code, true)
	for {
		res, err := auth.AwaitPairing(ctx, &hubv1.AwaitPairingRequest{Pairing: start.Pairing})
		if err != nil {
			return 0, err
		}
		if res.State != hubv1.PairingState_PAIRING_STATE_PENDING {
			return res.State, nil
		}
	}
}

// passkey calls navigator.credentials' method (get or create) with the
// hub's options, read from their JSON by PublicKeyCredential's parse, and
// returns the credential as JSON, as the web client does. A credential of
// null fails with none.
func passkey(method, parse, options, none string) (string, error) {
	json := js.Global().Get("JSON")
	publicKey := js.Global().Get("PublicKeyCredential").Call(parse, json.Call("parse", options))
	credential, err := await(js.Global().Get("navigator").Get("credentials").Call(method, map[string]any{"publicKey": publicKey}))
	if err != nil {
		return "", err
	}
	if credential.IsNull() {
		return "", errors.New(none)
	}
	return json.Call("stringify", credential.Call("toJSON")).String(), nil
}

// await waits for a promise and returns its value, or the message of the
// error it rejected with.
func await(promise js.Value) (js.Value, error) {
	type result struct {
		value js.Value
		err   error
	}
	settled := make(chan result, 1)
	resolve := js.FuncOf(func(_ js.Value, args []js.Value) any {
		settled <- result{value: args[0]}
		return nil
	})
	reject := js.FuncOf(func(_ js.Value, args []js.Value) any {
		settled <- result{err: errors.New(args[0].Get("message").String())}
		return nil
	})
	defer resolve.Release()
	defer reject.Release()
	promise.Call("then", resolve, reject)
	r := <-settled
	return r.value, r.err
}
