package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	"github.com/1molchuan/1molchuan-code/server/hub"
)

// admin runs an owner's command against the running hub's admin socket.
func admin(defaultData, cmd string, args []string) error {
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	dataDir := fs.String("data", defaultData, "the hub's state directory")
	fs.Parse(args)
	want := map[string]int{"pairings": 0, "devices": 0, "approve": 1, "deny": 1, "revoke": 1}
	n, ok := want[cmd]
	if !ok || fs.NArg() != n {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}

	socket := hub.AdminSocket(*dataDir)
	httpClient := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", socket)
		},
	}}
	devices := hubv1connect.NewDeviceServiceClient(connect.NewClient(connecthttp.NewTransport(httpClient, "http://hub")))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	out := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	defer out.Flush()
	switch cmd {
	case "pairings":
		res, err := devices.ListPairings(ctx, &hubv1.ListPairingsRequest{})
		if err != nil {
			return err
		}
		if len(res.Pairings) == 0 {
			fmt.Println("没有等待批准的设备")
			return nil
		}
		fmt.Fprintln(out, "CODE\tDEVICE\tKIND\tFROM\tVERIFIED\tEXPIRES")
		for _, p := range res.Pairings {
			fmt.Fprintf(out, "%s\t%s\t%s\t%s\t%v\t%s\n", p.Code, p.Title, kind(p.Kind), p.RemoteAddr, p.Proven,
				time.Until(p.ExpireTime.AsTime()).Round(time.Second))
		}
	case "approve", "deny":
		if _, err := devices.DecidePairing(ctx, &hubv1.DecidePairingRequest{Pairing: fs.Arg(0), Approve: cmd == "approve"}); err != nil {
			return err
		}
		fmt.Println(map[string]string{"approve": "已批准", "deny": "已拒绝"}[cmd])
	case "devices":
		res, err := devices.ListDevices(ctx, &hubv1.ListDevicesRequest{})
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "DEVICE\tTITLE\tKIND\tPAIRED\tLAST SEEN")
		for _, d := range res.Devices {
			fmt.Fprintf(out, "%s\t%s\t%s\t%s\t%s\n", strings.TrimPrefix(d.Name, "devices/"), d.Title, kind(d.Kind),
				d.CreateTime.AsTime().Local().Format(time.DateTime), d.LastSeenTime.AsTime().Local().Format(time.DateTime))
		}
	case "revoke":
		name := fs.Arg(0)
		if !strings.HasPrefix(name, "devices/") {
			name = "devices/" + name
		}
		if _, err := devices.RevokeDevice(ctx, &hubv1.RevokeDeviceRequest{Name: name}); err != nil {
			return err
		}
		fmt.Println("已移除", name)
	}
	return nil
}

func kind(k hubv1.DeviceKind) string {
	return map[hubv1.DeviceKind]string{
		hubv1.DeviceKind_DEVICE_KIND_PASSKEY:    "passkey",
		hubv1.DeviceKind_DEVICE_KIND_DEVICE_KEY: "device key",
	}[k]
}
