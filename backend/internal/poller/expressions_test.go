package poller

import (
	"context"
	"strings"
	"testing"

	"github.com/netmonitor/netmonitor/internal/dsl"
)

func TestApplyProbeExpressionsNonSNMP(t *testing.T) {
	p := &Poller{}
	j := job{
		DeviceID: "d1", DeviceName: "router-1", IP: "192.0.2.10", ProbeName: "HTTP",
		ProbeType: "tcp", ValueExpr: "RTT * 2",
		WarningExpr: `if(Loss > 10, "pérdida alta", "")`,
	}
	res := probeResult{OK: true, HasValue: true, Value: 10, RTT: 150, Loss: 25, Message: "TCP 443 abierto"}
	p.applyProbeExpressions(context.Background(), j, &res)
	if !res.HasValue || res.Value != 300 {
		t.Fatalf("value_expression not applied: %+v", res)
	}
	if !res.Warning || !strings.HasPrefix(res.Message, "pérdida alta · ") {
		t.Fatalf("warning_expression not applied: %+v", res)
	}
}

func TestApplyProbeExpressionsErrorAndSkipSNMP(t *testing.T) {
	p := &Poller{}
	j := job{
		DeviceID: "d1", DeviceName: "router-1", IP: "192.0.2.10", ProbeName: "Ping",
		ProbeType: "icmp", ErrorExpr: `if(RTT > 100, "demasiado lento", "")`,
	}
	res := probeResult{OK: true, Warning: true, HasValue: true, Value: 150, RTT: 150, Message: "3/3 respuestas"}
	p.applyProbeExpressions(context.Background(), j, &res)
	if res.OK || res.Warning || res.Message != "demasiado lento" {
		t.Fatalf("error_expression not applied: %+v", res)
	}

	snmpJob := job{DeviceID: "d1", ProbeType: "snmp", ValueExpr: "1 + 1"}
	snmpRes := probeResult{OK: true, HasValue: true, Value: 7}
	p.applyProbeExpressions(context.Background(), snmpJob, &snmpRes)
	if snmpRes.Value != 7 {
		t.Fatalf("SNMP expressions must remain handled by probeSNMP, got %+v", snmpRes)
	}
}

func TestAvailabilityExpressionUsesProbeVars(t *testing.T) {
	p := &Poller{}
	j := job{
		DeviceID: "d1", DeviceName: "router-1", IP: "192.0.2.10", ProbeName: "HTTP",
		ProbeType: "http", AvailableExpr: "RTT > 100 && Status == \"up\"",
	}
	res := probeResult{OK: true, HasValue: true, RTT: 150, Message: "HTTP 200"}
	ok, err := p.evaluateAvailability(context.Background(), j, res)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected availability expression to be true")
	}
	res.RTT = 50
	ok, err = p.evaluateAvailability(context.Background(), j, res)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("expected availability expression to be false")
	}
}

func TestClassifyProbeValueTextAndNumber(t *testing.T) {
	ctx := &dsl.Context{
		OIDs: map[string]any{"1.3.6.1.2.1.1.3.0": float64(((4*24+5)*60 + 12) * 60 * 100)},
	}
	f, text, numeric, textResult := evalValueExpression(`uptime_format(oid("1.3.6.1.2.1.1.3.0"))`, ctx)
	if numeric || !textResult || f != 0 || text != "4d 5h 12m" {
		t.Fatalf("uptime expression should be text: f=%v text=%q numeric=%v textResult=%v", f, text, numeric, textResult)
	}
	f, text, numeric, textResult = evalValueExpression(`round(oid("1.3.6.1.2.1.1.3.0") / 100, 0)`, ctx)
	if !numeric || textResult || text != "" || f <= 0 {
		t.Fatalf("numeric expression failed: f=%v text=%q numeric=%v textResult=%v", f, text, numeric, textResult)
	}
}

func TestApplyProbeExpressionsTextField(t *testing.T) {
	p := &Poller{}
	j := job{
		DeviceID: "d1", DeviceName: "router-1", IP: "192.0.2.10", ProbeName: "Uptime",
		ProbeType: "tcp", ValueExpr: `"12d 4h 08m"`,
	}
	res := probeResult{OK: true, HasValue: true, Value: 99, RTT: 10, Message: "TCP abierto"}
	p.applyProbeExpressions(context.Background(), j, &res)
	if res.HasValue || res.Value != 0 || res.ValueText != "12d 4h 08m" {
		t.Fatalf("text value_expression not applied: %+v", res)
	}
}

func TestCPUExpressionAveragesProcessorLoad(t *testing.T) {
	ctx := &dsl.Context{
		OIDs:    map[string]any{},
		Columns: map[string][]float64{"1.3.6.1.2.1.25.3.3.1.2": {10, 20, 30}},
	}
	f, text, numeric, textResult := evalValueExpression(`round(avg(oid_column("1.3.6.1.2.1.25.3.3.1.2")), 0)`, ctx)
	if !numeric || textResult || text != "" || f != 20 {
		t.Fatalf("CPU expression failed: f=%v text=%q numeric=%v textResult=%v", f, text, numeric, textResult)
	}
}
