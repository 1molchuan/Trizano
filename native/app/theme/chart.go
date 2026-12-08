package theme

// The colors of the host telemetry charts (--chart-usage, --chart-net-down,
// --chart-net-up): green usage, cyan received, purple sent.
var (
	ChartUsage   = prop("--chart-usage")
	ChartNetDown = prop("--chart-net-down")
	ChartNetUp   = prop("--chart-net-up")
)
