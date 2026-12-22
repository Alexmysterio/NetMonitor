package poller

import (
	"context"
	"strings"
	"testing"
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
