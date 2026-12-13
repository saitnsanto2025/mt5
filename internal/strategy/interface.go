// internal/strategy/interface.go
package strategy

import "github.com/sdcoffey/techan"

// DetailedSignal represents a rich trading signal with metadata used across strategies.
type DetailedSignal struct {
	Direction      int
	Confidence     float64
	SignalStrength float64
	EntryPrice     float64
	StopLoss       float64
	TakeProfit1    float64
	TakeProfit2    float64
	RiskReward     float64
	RiskLevel      string
	Category       string
	Reasoning      string
}

// Strategy produces  1 = buy, -1 = sell, 0 = hold
type Strategy interface {
	Signal(index int) int
}

// MultiSymbolStrategy extends Strategy to support analysis of different series
type MultiSymbolStrategy interface {
	Strategy
	SignalWithSeries(series *techan.TimeSeries, index int) int
}

// SeriesUpdater is an optional interface that strategies can implement
// to allow their series reference to be updated during live trading
type SeriesUpdater interface {
	UpdateSeries(series *techan.TimeSeries)
}

// SignalStrengthProvider provides signal strength/confidence information
// for dynamic position sizing and risk management
type SignalStrengthProvider interface {
	GetSignalStrength(index int) float64 // Returns 0.0 to 1.0
}

// ConfidenceProvider provides detailed confidence information
type ConfidenceProvider interface {
	GetConfidence(index int) float64 // Returns 0.0 to 1.0
}

// RiskLevelProvider provides risk assessment for signals
type RiskLevelProvider interface {
	GetRiskLevel(index int) string // Returns "LOW", "MEDIUM", "HIGH"
}

// EntryTargetsProvider provides dynamic entry targets based on signal analysis
type EntryTargetsProvider interface {
	GetEntryTargets(index int) (entryPrice, stopLoss, takeProfit1, takeProfit2 float64)
}

// RiskRewardProvider provides risk/reward ratio information
type RiskRewardProvider interface {
	GetRiskReward(index int) float64
}

// DynamicTradingStrategy combines all enhanced interfaces for comprehensive signal analysis
type DynamicTradingStrategy interface {
	Strategy
	SignalStrengthProvider
	ConfidenceProvider
	RiskLevelProvider
	EntryTargetsProvider
	RiskRewardProvider
}

// DetailedSignalProvider exposes a detailed signal snapshot for a given index.
type DetailedSignalProvider interface {
	DetailedSignal(index int) DetailedSignal
}

// DetailedSignalWithSeriesProvider exposes detailed signal data using an explicit series.
type DetailedSignalWithSeriesProvider interface {
	DetailedSignalProvider
	DetailedSignalWithSeries(series *techan.TimeSeries, index int) DetailedSignal
}
