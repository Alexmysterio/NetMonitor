package poller

import (
	"context"
	"strconv"
	"strings"

	"github.com/netmonitor/netmonitor/internal/dsl"
)

// probeDSLContext exposes both the device-level SNMP state and the current
// probe result to expressions configured on any probe type.
func (p *Poller) probeDSLContext(ctx context.Context, j job, res probeResult) *dsl.Context {
	oids := map[string]any{}
	columns := map[string][]float64{}
	rates := map[string]float64{}
	if p.store != nil {
		for k, v := range p.store.GetOIDs(ctx, j.DeviceID) {
			oids[k] = v
		}
		for k, v := range p.store.GetColumns(ctx, j.DeviceID) {
			columns[k] = v
		}
		for k, v := range p.store.GetRates(ctx, j.DeviceID) {
			rates[k] = v
		}
	}
	for k, v := range res.OIDs {
		oids[k] = v
	}
	for k, v := range res.Columns {
		columns[k] = v
	}
	for k, v := range res.Rates {
		rates[k] = v
	}
	status := "up"
	if res.Warning {
		status = "warning"
	}
	if !res.OK {
		status = "down"
	}
	value := res.ValueText
	if res.HasValue {
		value = dsl.Stringify(res.Value)
	}
	vars := map[string]string{
		"Device.Name":         j.DeviceName,
		"Device.FirstAddress": cleanHost(j.IP),
		"Probe.Name":          j.ProbeName,
		"Probe.Type":          j.ProbeType,
		"Value":               value,
		"RTT":                 dsl.Stringify(res.RTT),
		"Loss":                dsl.Stringify(res.Loss),
		"Message":             res.Message,
		"Status":              status,
		"Probe.Value":         value,
		"Probe.RTT":           dsl.Stringify(res.RTT),
		"Probe.Loss":          dsl.Stringify(res.Loss),
		"Probe.Message":       res.Message,
		"Probe.Status":        status,
	}
	return &dsl.Context{OIDs: oids, Columns: columns, Rates: rates, Vars: vars}
}

// applyProbeExpressions evaluates value, error and warning expressions for any
// probe type. SNMP probes already evaluate them with their richer OID/rate
// context, and Function probes use value_expression as their source query.
func (p *Poller) applyProbeExpressions(ctx context.Context, j job, res *probeResult) {
	if res == nil || !res.OK || j.ProbeType == "snmp" {
		return
	}
	dslCtx := p.probeDSLContext(ctx, j, *res)
	skipValue := j.ProbeType == "function"
	applyExpressions(j, res, dslCtx, skipValue)
}

func applyExpressions(j job, res *probeResult, dslCtx *dsl.Context, skipValue bool) {
	if res == nil || !res.OK || dslCtx == nil {
		return
	}
	if !skipValue && strings.TrimSpace(j.ValueExpr) != "" {
		if f, text, numeric, textResult := evalValueExpression(j.ValueExpr, dslCtx); numeric {
			res.Value = f
			res.HasValue = true
			res.ValueText = ""
			updateValueVars(dslCtx, f)
		} else if textResult {
			res.Value = 0
			res.HasValue = false
			res.ValueText = text
			if dslCtx.Vars != nil {
				dslCtx.Vars["Value"] = text
				dslCtx.Vars["Probe.Value"] = text
			}
		}
	}
	if strings.TrimSpace(j.ErrorExpr) != "" {
		if expr, err := dsl.Parse(j.ErrorExpr); err == nil {
			if out, err := expr.Eval(dslCtx); err == nil {
				msg := strings.TrimSpace(dsl.Stringify(out))
				if msg != "" {
					res.OK = false
					res.Warning = false
					res.Message = msg
					return
				}
			}
		}
	}
	if strings.TrimSpace(j.WarningExpr) != "" {
		if expr, err := dsl.Parse(j.WarningExpr); err == nil {
			if out, err := expr.Eval(dslCtx); err == nil {
				msg := strings.TrimSpace(dsl.Stringify(out))
				if msg != "" {
					res.Warning = true
					if strings.TrimSpace(res.Message) == "" {
						res.Message = msg
					} else {
						res.Message = msg + " · " + res.Message
					}
				}
			}
		}
	}
}

func updateValueVars(ctx *dsl.Context, value float64) {
	if ctx == nil || ctx.Vars == nil {
		return
	}
	text := strconv.FormatFloat(value, 'f', 6, 64)
	text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	if text == "" || text == "-" {
		text = "0"
	}
	ctx.Vars["Value"] = text
	ctx.Vars["Probe.Value"] = text
}

func (p *Poller) evaluateAvailability(ctx context.Context, j job, res probeResult) (bool, error) {
	expr, err := dsl.Parse(j.AvailableExpr)
	if err != nil {
		return false, err
	}
	out, err := expr.Eval(p.probeDSLContext(ctx, j, res))
	if err != nil {
		return false, err
	}
	switch v := out.(type) {
	case bool:
		return v, nil
	case nil:
		return false, nil
	default:
		return strings.TrimSpace(dsl.Stringify(v)) != "", nil
	}
}
