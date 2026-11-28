package valuation

import "testing"

func TestApplyMarket(t *testing.T) {
	v := Verdict{Decision: DecisionPegar, Confidence: 0.7, Source: SourceWeightsOnly}
	got := ApplyMarket(v, Estimate{Low: 9, High: 11, Currency: "chaos"})
	if got.Estimate == nil || got.Estimate.Low != 9 {
		t.Errorf("estimate = %+v", got.Estimate)
	}
	if got.Confidence != 0.9 {
		t.Errorf("confidence = %v, want 0.9 (0.7 + 0.2 com mercado)", got.Confidence)
	}
	if got.Source != SourceTrade {
		t.Errorf("source = %q", got.Source)
	}
}

func TestPredictNeedsSamples(t *testing.T) {
	if _, _, ok := Predict([]Sample{{Score: 10, Mid: 5}}, 10); ok {
		t.Error("< 3 amostras não devem produzir banda")
	}
	samples := []Sample{{40, 1.5}, {60, 2.0}, {79, 2.5}}
	low, high, ok := Predict(samples, 79)
	if !ok || low <= 0 || high <= low {
		t.Fatalf("Predict = %d,%d,%v", low, high, ok)
	}
	// regressão ~0.0256x+0.47 em79 ≈ 2.49 → banda ±20% ≈ [2,3]
	if low < 1 || high > 4 {
		t.Errorf("banda fora do esperado: [%d,%d]", low, high)
	}
	// inclinação negativa/corrompida não deve produzir banda
	if _, _, ok := Predict([]Sample{{10, 100}, {20, 50}, {30, 10}}, 15); ok {
		// a é negativo → ok=false
		t.Error("inclinação negativa deve ser rejeitada")
	}
}

func TestApplyDivergence(t *testing.T) {
	// mercado muito abaixo do previsto: PEGAR vira VERIFICAR
	v := Verdict{Decision: DecisionPegar, Estimate: &Estimate{Low: 1, High: 2}}
	got := ApplyDivergence(v, 40, 60) // pMid 50; mid 1.5 < 30
	if got.Decision != DecisionVerificar {
		t.Errorf("decision = %q, want VERIFICAR", got.Decision)
	}
	if len(got.Reasons) == 0 {
		t.Error("razão ausente")
	}

	// mercado muito acima: flag barato_demais
	v2 := Verdict{Decision: DecisionIgnorar, Estimate: &Estimate{Low: 90, High: 110}}
	got2 := ApplyDivergence(v2, 10, 20) // pMid 15; mid 100 > 24
	if got2.Flag != "barato_demais" {
		t.Errorf("flag = %q, want barato_demais", got2.Flag)
	}

	// sem estimate → intocado (Q-13)
	v3 := Verdict{Decision: DecisionPegar}
	if got3 := ApplyDivergence(v3, 10, 20); got3.Decision != DecisionPegar || got3.Flag != "" {
		t.Error("sem mercado não pode mudar o veredito")
	}
}

func TestRelevantMods(t *testing.T) {
	e := New()
	item := fixtureItem(t, "rare.txt")
	mods := e.RelevantMods(item, DefaultProfile(), 4)
	if len(mods) != 4 {
		t.Fatalf("mods = %v, want 4", mods)
	}
	if mods[0] != "+58 to maximum Life" { // maior peso primeiro
		t.Errorf("primeiro = %q, want life (30)", mods[0])
	}
}
