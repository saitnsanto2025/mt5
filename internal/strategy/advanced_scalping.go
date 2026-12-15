// internal/strategy/advanced_scalping.go
package strategy

import (
	"fmt"
	"math"
	"strings"

	"github.com/sdcoffey/techan"
)

// AdvancedScalpingStrategy implements a high-probability scalping strategy
// that combines multiple technical indicators for superior win rates
type AdvancedScalpingStrategy struct {
	series                  *techan.TimeSeries
	rsiPeriod               int
	bbPeriod                int
	bbStdDev                float64
	volumeSMAPeriod         int
	supportResistancePeriod int
	atrPeriod               int

	// Calculated indicators
	rsi              []float64
	bbUpper          []float64
	bbMiddle         []float64
	bbLower          []float64
	volumeSMA        []float64
	atr              []float64
	supportLevels    []float64
	resistanceLevels []float64
	momentum         []float64

	// Price data
	closePrices []float64
	highPrices  []float64
	lowPrices   []float64
	volumes     []float64

	initialized        bool
	lastSignalIndex    int // Prevent consecutive signals on same bar
	lastSignalBySeries map[*techan.TimeSeries]int
	lastDetailedSignal DetailedSignal
	lastDetailedIndex  int
	lastDetailedSeries *techan.TimeSeries
}

// NewAdvancedScalpingStrategyWithConfig creates a new scalping strategy with custom parameters
func NewAdvancedScalpingStrategyWithConfig(series *techan.TimeSeries, rsiPeriod, bbPeriod int, bbStdDev float64, volumeSMAPeriod, supportResistancePeriod int) (*AdvancedScalpingStrategy, error) {
	if series == nil {
		return nil, fmt.Errorf("advanced Scalping: time series cannot be nil")
	}

	strat := &AdvancedScalpingStrategy{
		series:                  series,
		rsiPeriod:               rsiPeriod,
		bbPeriod:                bbPeriod,
		bbStdDev:                bbStdDev,
		volumeSMAPeriod:         volumeSMAPeriod,
		supportResistancePeriod: supportResistancePeriod,
		atrPeriod:               14,
		initialized:             false,
		lastSignalIndex:         -1,
		lastDetailedIndex:       -1,
	}

	// Initialize if data is available
	if len(series.Candles) > 0 {
		return strat.Initialize()
	}

	return strat, nil
}

// Initialize calculates all indicators
func (s *AdvancedScalpingStrategy) Initialize() (*AdvancedScalpingStrategy, error) {
	if len(s.series.Candles) == 0 {
		return s, nil
	}

	candleCount := len(s.series.Candles)

	// Need enough data for calculations
	minRequired := int(math.Max(float64(s.supportResistancePeriod), float64(s.bbPeriod)))
	if candleCount < minRequired {
		return s, nil
	}

	// Extract price and volume data
	s.extractPriceData()

	// Calculate all indicators
	s.calculateRSI()
	s.calculateBollingerBands()
	s.calculateVolumeSMA()
	s.calculateATR()
	s.calculateSupportResistance()
	s.calculateMomentum()

	s.initialized = true
	return s, nil
}

// extractPriceData extracts OHLCV data from candles
func (s *AdvancedScalpingStrategy) extractPriceData() {
	candleCount := len(s.series.Candles)
	s.closePrices = make([]float64, candleCount)
	s.highPrices = make([]float64, candleCount)
	s.lowPrices = make([]float64, candleCount)
	s.volumes = make([]float64, candleCount)

	for i, candle := range s.series.Candles {
		s.closePrices[i] = candle.ClosePrice.Float()
		s.highPrices[i] = candle.MaxPrice.Float()
		s.lowPrices[i] = candle.MinPrice.Float()
		s.volumes[i] = candle.Volume.Float()
	}
}

// calculateRSI calculates the Relative Strength Index
func (s *AdvancedScalpingStrategy) calculateRSI() {
	candleCount := len(s.closePrices)
	s.rsi = make([]float64, candleCount)

	if candleCount < s.rsiPeriod+1 {
		return
	}

	// Calculate price changes
	changes := make([]float64, candleCount-1)
	for i := 1; i < candleCount; i++ {
		changes[i-1] = s.closePrices[i] - s.closePrices[i-1]
	}

	// Calculate initial averages
	var avgGain, avgLoss float64
	for i := 0; i < s.rsiPeriod; i++ {
		if changes[i] > 0 {
			avgGain += changes[i]
		} else {
			avgLoss += -changes[i]
		}
	}
	avgGain /= float64(s.rsiPeriod)
	avgLoss /= float64(s.rsiPeriod)

	// Calculate RSI
	for i := s.rsiPeriod; i < candleCount; i++ {
		if i > s.rsiPeriod {
			// Smoothed averages
			change := changes[i-1]
			if change > 0 {
				avgGain = (avgGain*float64(s.rsiPeriod-1) + change) / float64(s.rsiPeriod)
				avgLoss = (avgLoss * float64(s.rsiPeriod-1)) / float64(s.rsiPeriod)
			} else {
				avgGain = (avgGain * float64(s.rsiPeriod-1)) / float64(s.rsiPeriod)
				avgLoss = (avgLoss*float64(s.rsiPeriod-1) + (-change)) / float64(s.rsiPeriod)
			}
		}

		if avgLoss == 0 {
			s.rsi[i] = 100
		} else {
			rs := avgGain / avgLoss
			s.rsi[i] = 100 - (100 / (1 + rs))
		}
	}
}

// calculateBollingerBands calculates Bollinger Bands
func (s *AdvancedScalpingStrategy) calculateBollingerBands() {
	candleCount := len(s.closePrices)
	s.bbUpper = make([]float64, candleCount)
	s.bbMiddle = make([]float64, candleCount)
	s.bbLower = make([]float64, candleCount)

	if candleCount < s.bbPeriod {
		return
	}

	for i := s.bbPeriod - 1; i < candleCount; i++ {
		// Calculate SMA
		sum := 0.0
		for j := i - s.bbPeriod + 1; j <= i; j++ {
			sum += s.closePrices[j]
		}
		sma := sum / float64(s.bbPeriod)
		s.bbMiddle[i] = sma

		// Calculate standard deviation
		variance := 0.0
		for j := i - s.bbPeriod + 1; j <= i; j++ {
			variance += math.Pow(s.closePrices[j]-sma, 2)
		}
		stdDev := math.Sqrt(variance / float64(s.bbPeriod))

		s.bbUpper[i] = sma + (s.bbStdDev * stdDev)
		s.bbLower[i] = sma - (s.bbStdDev * stdDev)
	}
}

// calculateVolumeSMA calculates volume moving average
func (s *AdvancedScalpingStrategy) calculateVolumeSMA() {
	candleCount := len(s.volumes)
	s.volumeSMA = make([]float64, candleCount)

	if candleCount < s.volumeSMAPeriod {
		return
	}

	// Check if we have any non-zero volume data
	hasVolumeData := false
	for _, vol := range s.volumes {
		if vol > 0 {
			hasVolumeData = true
			break
		}
	}

	for i := s.volumeSMAPeriod - 1; i < candleCount; i++ {
		sum := 0.0
		for j := i - s.volumeSMAPeriod + 1; j <= i; j++ {
			sum += s.volumes[j]
		}
		s.volumeSMA[i] = sum / float64(s.volumeSMAPeriod)

		// If no volume data available, use price-based volume proxy
		if !hasVolumeData {
			// Use price volatility as volume proxy for crypto
			if i > 0 {
				priceChange := math.Abs(s.closePrices[i] - s.closePrices[i-1])
				s.volumeSMA[i] = priceChange / s.closePrices[i] * 1000 // Normalized volatility proxy
			}
		}
	}
}

// calculateATR calculates Average True Range for volatility
func (s *AdvancedScalpingStrategy) calculateATR() {
	candleCount := len(s.closePrices)
	s.atr = make([]float64, candleCount)

	if candleCount < s.atrPeriod+1 {
		return
	}

	// Calculate True Range for each period
	trueRanges := make([]float64, candleCount-1)
	for i := 1; i < candleCount; i++ {
		tr1 := s.highPrices[i] - s.lowPrices[i]
		tr2 := math.Abs(s.highPrices[i] - s.closePrices[i-1])
		tr3 := math.Abs(s.lowPrices[i] - s.closePrices[i-1])
		trueRanges[i-1] = math.Max(tr1, math.Max(tr2, tr3))
	}

	// Calculate initial ATR
	sum := 0.0
	for i := 0; i < s.atrPeriod; i++ {
		sum += trueRanges[i]
	}
	s.atr[s.atrPeriod] = sum / float64(s.atrPeriod)

	// Calculate subsequent ATRs using smoothing
	for i := s.atrPeriod + 1; i < candleCount; i++ {
		s.atr[i] = (s.atr[i-1]*float64(s.atrPeriod-1) + trueRanges[i-1]) / float64(s.atrPeriod)
	}
}

// calculateSupportResistance identifies key support and resistance levels
func (s *AdvancedScalpingStrategy) calculateSupportResistance() {
	candleCount := len(s.closePrices)
	s.supportLevels = make([]float64, candleCount)
	s.resistanceLevels = make([]float64, candleCount)

	if candleCount < s.supportResistancePeriod {
		return
	}

	for i := s.supportResistancePeriod; i < candleCount; i++ {
		// Find local minima and maxima in the lookback period
		minPrice := math.Inf(1)
		maxPrice := math.Inf(-1)

		for j := i - s.supportResistancePeriod; j < i; j++ {
			if s.lowPrices[j] < minPrice {
				minPrice = s.lowPrices[j]
			}
			if s.highPrices[j] > maxPrice {
				maxPrice = s.highPrices[j]
			}
		}

		s.supportLevels[i] = minPrice
		s.resistanceLevels[i] = maxPrice
	}
}

// calculateMomentum calculates price momentum
func (s *AdvancedScalpingStrategy) calculateMomentum() {
	candleCount := len(s.closePrices)
	s.momentum = make([]float64, candleCount)

	momentumPeriod := 10
	if candleCount < momentumPeriod {
		return
	}

	for i := momentumPeriod; i < candleCount; i++ {
		s.momentum[i] = s.closePrices[i] - s.closePrices[i-momentumPeriod]
	}
}

// Signal generates trading signals
func (s *AdvancedScalpingStrategy) Signal(index int) int {
	signal := s.GenerateDetailedSignal(index)
	s.lastDetailedSignal = signal
	s.lastDetailedIndex = index
	s.lastDetailedSeries = s.series
	return signal.Direction
}

// DetailedSignal returns a cached or freshly generated detailed signal for the current series.
func (s *AdvancedScalpingStrategy) DetailedSignal(index int) DetailedSignal {
	if s.initialized && s.lastDetailedSeries == s.series && s.lastDetailedIndex == index {
		return s.lastDetailedSignal
	}

	originalLastIndex := s.lastSignalIndex
	s.lastSignalIndex = -1
	signal := s.GenerateDetailedSignal(index)
	s.lastSignalIndex = originalLastIndex
	s.lastDetailedSignal = signal
	s.lastDetailedIndex = index
	s.lastDetailedSeries = s.series
	return signal
}

// DetailedSignalWithSeries returns a detailed signal for a supplied series without altering state.
func (s *AdvancedScalpingStrategy) DetailedSignalWithSeries(series *techan.TimeSeries, index int) DetailedSignal {
	if series != nil && s.lastDetailedSeries == series && s.lastDetailedIndex == index {
		return s.lastDetailedSignal
	}

	if series == nil {
		return DetailedSignal{}
	}

	originalSeries := s.series
	originalInitialized := s.initialized
	originalLastIndex := s.lastSignalIndex

	s.series = series
	s.initialized = false
	s.lastSignalIndex = -1
	s.Initialize()

	signal := s.GenerateDetailedSignal(index)

	s.series = originalSeries
	s.initialized = originalInitialized
	s.lastSignalIndex = originalLastIndex
	s.lastDetailedSignal = signal
	s.lastDetailedIndex = index
	s.lastDetailedSeries = series
	return signal
}

// GenerateDetailedSignal generates comprehensive trading signals with detailed information
func (s *AdvancedScalpingStrategy) GenerateDetailedSignal(index int) DetailedSignal {
	signal := DetailedSignal{Direction: 0, Confidence: 0.0}

	// Basic validation checks
	if !s.initialized || index < 0 || index >= len(s.closePrices) {
		return signal
	}

	// Don't generate signals on consecutive bars
	if index == s.lastSignalIndex {
		return signal
	}

	// Need minimum historical data
	minIndex := int(math.Max(float64(s.supportResistancePeriod), float64(s.bbPeriod)))
	if index < minIndex {
		return signal
	}

	currentPrice := s.closePrices[index]
	confidence := 0.0
	var reasoning []string
	signalStrength := 0.0

	// 1. RSI Analysis (25% weight) - More lenient validation
	if index > 0 && len(s.rsi) > index && len(s.rsi) > index-1 {
		rsiCurrent := s.rsi[index]
		rsiPrevious := s.rsi[index-1]

		// Balanced RSI signals - moderately strict conditions
		if rsiCurrent < 30 {
			if rsiCurrent < 20 {
				signalStrength += 1.5 // Very oversold
				confidence += 0.35
				reasoning = append(reasoning, "RSI very oversold (<20)")
			} else {
				signalStrength += 1.0 // Oversold
				confidence += 0.25
				reasoning = append(reasoning, "RSI oversold (<30)")
			}

			// Additional boost if RSI is turning up
			if rsiCurrent > rsiPrevious {
				signalStrength += 0.4
				confidence += 0.12
				reasoning = append(reasoning, "RSI turning up from oversold")
			}
		} else if rsiCurrent > 70 {
			if rsiCurrent > 80 {
				signalStrength -= 1.5 // Very overbought
				confidence += 0.35
				reasoning = append(reasoning, "RSI very overbought (>80)")
			} else {
				signalStrength -= 1.0 // Overbought
				confidence += 0.25
				reasoning = append(reasoning, "RSI overbought (>70)")
			}

			// Additional boost if RSI is turning down
			if rsiCurrent < rsiPrevious {
				signalStrength -= 0.4
				confidence += 0.12
				reasoning = append(reasoning, "RSI turning down from overbought")
			}
		}

		// RSI momentum signals with stricter thresholds
		if rsiCurrent > 35 && rsiCurrent < 65 {
			if rsiCurrent > rsiPrevious+5 {
				signalStrength += 0.6
				confidence += 0.2
				reasoning = append(reasoning, "RSI strong upward momentum")
			} else if rsiCurrent < rsiPrevious-5 {
				signalStrength -= 0.6
				confidence += 0.2
				reasoning = append(reasoning, "RSI strong downward momentum")
			}
		}
	}

	// 2. Bollinger Band Analysis (25% weight) - More lenient validation
	if index > 0 && len(s.bbLower) > index && len(s.bbUpper) > index && len(s.bbMiddle) > index {
		bbUpper := s.bbUpper[index]
		bbLower := s.bbLower[index]
		bbMiddle := s.bbMiddle[index]

		// Only proceed if we have valid BB values
		if bbUpper > bbLower && bbMiddle > 0 {
			bbWidth := bbUpper - bbLower
			pricePosition := (currentPrice - bbLower) / bbWidth

			// Balanced BB signals - moderate distance requirements
			distanceFromLower := (bbLower - currentPrice) / bbLower
			distanceFromUpper := (currentPrice - bbUpper) / bbUpper

			if currentPrice <= bbLower {
				if distanceFromLower > 0.003 { // 0.3% below
					signalStrength += 1.2
					confidence += 0.3
					reasoning = append(reasoning, "Price significantly below BB lower band")
				} else {
					signalStrength += 0.9
					confidence += 0.22
					reasoning = append(reasoning, "Price at BB lower band")
				}

				// Extra boost if breaking below
				if len(s.closePrices) > index-1 && s.closePrices[index-1] > s.bbLower[index-1] {
					signalStrength += 0.5
					confidence += 0.15
					reasoning = append(reasoning, "Price breaking below BB lower band")
				}
			} else if currentPrice >= bbUpper {
				if distanceFromUpper > 0.003 { // 0.3% above
					signalStrength -= 1.2
					confidence += 0.3
					reasoning = append(reasoning, "Price significantly above BB upper band")
				} else {
					signalStrength -= 0.9
					confidence += 0.22
					reasoning = append(reasoning, "Price at BB upper band")
				}

				// Extra boost if breaking above
				if len(s.closePrices) > index-1 && s.closePrices[index-1] < s.bbUpper[index-1] {
					signalStrength -= 0.5
					confidence += 0.15
					reasoning = append(reasoning, "Price breaking above BB upper band")
				}
			}

			// Medium strength signals based on position within bands
			if pricePosition < 0.2 {
				signalStrength += 0.6
				confidence += 0.18
				reasoning = append(reasoning, "Price in lower 20% of BB")
			} else if pricePosition > 0.8 {
				signalStrength -= 0.6
				confidence += 0.18
				reasoning = append(reasoning, "Price in upper 20% of BB")
			}

			// BB squeeze detection (low volatility)
			if bbWidth/bbMiddle < 0.02 { // Very tight bands
				confidence += 0.1 // Potential for breakout
				reasoning = append(reasoning, "BB squeeze - low volatility")
			}
		}
	}

	// 3. Volume Confirmation (20% weight) - More flexible
	if len(s.volumes) > index && len(s.volumeSMA) > index {
		currentVolume := s.volumes[index]
		avgVolume := s.volumeSMA[index]

		// Balanced volume requirements for confirmation
		if avgVolume > 0 {
			volumeRatio := currentVolume / avgVolume
			if volumeRatio > 2.5 {
				confidence += 0.2
				signalStrength *= 1.4 // Strong amplification
				reasoning = append(reasoning, fmt.Sprintf("Exceptional volume (%.1fx avg)", volumeRatio))
			} else if volumeRatio > 1.8 {
				confidence += 0.15
				signalStrength *= 1.25 // Good amplification
				reasoning = append(reasoning, fmt.Sprintf("High volume (%.1fx avg)", volumeRatio))
			} else if volumeRatio > 1.3 {
				confidence += 0.1
				signalStrength *= 1.1 // Slight amplification
				reasoning = append(reasoning, fmt.Sprintf("Above average volume (%.1fx avg)", volumeRatio))
			} else if volumeRatio < 0.6 {
				// Minor penalty for low volume signals
				confidence -= 0.05
				signalStrength *= 0.9
				reasoning = append(reasoning, "Below average volume")
			}
		} else {
			// Use price volatility as volume proxy
			if index > 0 {
				priceChange := math.Abs(currentPrice - s.closePrices[index-1])
				volatility := priceChange / currentPrice
				if volatility > 0.02 { // 2% price movement
					confidence += 0.1
					signalStrength *= 1.1
					reasoning = append(reasoning, "High price volatility")
				}
			}
		}
	}

	// 4. Support/Resistance Analysis (15% weight) - More flexible
	if len(s.atr) > index && len(s.supportLevels) > index && len(s.resistanceLevels) > index {
		atrValue := s.atr[index]
		support := s.supportLevels[index]
		resistance := s.resistanceLevels[index]

		// Use ATR for tolerance, with fallback
		tolerance := atrValue
		if tolerance <= 0 {
			tolerance = currentPrice * 0.01 // 1% fallback tolerance
		}

		// Support/Resistance proximity
		if support > 0 {
			distanceToSupport := math.Abs(currentPrice - support)
			if distanceToSupport < tolerance {
				signalStrength += 0.7
				confidence += 0.15
				reasoning = append(reasoning, "Near key support level")
			} else if distanceToSupport < tolerance*2 {
				signalStrength += 0.3
				confidence += 0.1
				reasoning = append(reasoning, "Approaching support level")
			}
		}

		if resistance > 0 {
			distanceToResistance := math.Abs(currentPrice - resistance)
			if distanceToResistance < tolerance {
				signalStrength -= 0.7
				confidence += 0.15
				reasoning = append(reasoning, "Near key resistance level")
			} else if distanceToResistance < tolerance*2 {
				signalStrength -= 0.3
				confidence += 0.1
				reasoning = append(reasoning, "Approaching resistance level")
			}
		}
	}

	// 5. Momentum Analysis (15% weight) - More flexible
	if len(s.momentum) > index && index > 0 {
		momentum := s.momentum[index]
		if len(s.momentum) > index-1 {
			prevMomentum := s.momentum[index-1]

			// Strong momentum signals
			if momentum > 0 && momentum > math.Abs(prevMomentum) {
				signalStrength += 0.6
				confidence += 0.15
				reasoning = append(reasoning, "Strong positive momentum")
			} else if momentum < 0 && math.Abs(momentum) > math.Abs(prevMomentum) {
				signalStrength -= 0.6
				confidence += 0.15
				reasoning = append(reasoning, "Strong negative momentum")
			}

			// Momentum direction change
			if momentum > 0 && prevMomentum < 0 {
				signalStrength += 0.4
				confidence += 0.1
				reasoning = append(reasoning, "Momentum turning positive")
			} else if momentum < 0 && prevMomentum > 0 {
				signalStrength -= 0.4
				confidence += 0.1
				reasoning = append(reasoning, "Momentum turning negative")
			}
		}
	}

	// Generate signal with balanced thresholds
	minConfidence := 0.35    // Balanced for quality and frequency
	minSignalStrength := 1.2 // Balanced for signal strength

	if signalStrength >= minSignalStrength && confidence >= minConfidence {
		signal.Direction = 1
		signal.Confidence = math.Min(confidence, 1.0) // Cap at 1.0
		signal.SignalStrength = signalStrength
		signal.Category = "BUY"
	} else if signalStrength <= -minSignalStrength && confidence >= minConfidence {
		signal.Direction = -1
		signal.Confidence = math.Min(confidence, 1.0) // Cap at 1.0
		signal.SignalStrength = signalStrength
		signal.Category = "SELL"
	} else {
		// Still set confidence even if no signal
		signal.Confidence = math.Min(confidence, 1.0)
		signal.SignalStrength = signalStrength
		signal.Category = "HOLD"
	}

	// Calculate entry price and targets if we have a signal
	if signal.Direction != 0 {
		s.lastSignalIndex = index
		signal.EntryPrice = currentPrice

		// Calculate ATR-based targets with fallback
		atrValue := 0.0
		if len(s.atr) > index && s.atr[index] > 0 {
			atrValue = s.atr[index]
		} else {
			atrValue = currentPrice * 0.008 // 0.8% fallback ATR
		}

		// Adjust risk/reward based on signal confidence
		stopMultiplier := 1.2 - (signal.Confidence * 0.3)    // Tighter stops for higher confidence
		profitMultiplier1 := 2.5 + (signal.Confidence * 1.0) // Higher targets for higher confidence
		profitMultiplier2 := 4.0 + (signal.Confidence * 2.0) // Much higher extended targets

		if signal.Direction == 1 { // Buy signal
			signal.StopLoss = currentPrice - (atrValue * stopMultiplier)
			signal.TakeProfit1 = currentPrice + (atrValue * profitMultiplier1)
			signal.TakeProfit2 = currentPrice + (atrValue * profitMultiplier2)
		} else { // Sell signal
			signal.StopLoss = currentPrice + (atrValue * stopMultiplier)
			signal.TakeProfit1 = currentPrice - (atrValue * profitMultiplier1)
			signal.TakeProfit2 = currentPrice - (atrValue * profitMultiplier2)
		}

		// Calculate risk/reward ratio
		riskAmount := math.Abs(signal.EntryPrice - signal.StopLoss)
		rewardAmount := math.Abs(signal.TakeProfit1 - signal.EntryPrice)
		if riskAmount > 0 {
			signal.RiskReward = rewardAmount / riskAmount
		} else {
			signal.RiskReward = 2.0 // Default R/R ratio
		}

		// Build reasoning string
		if len(reasoning) > 0 {
			signal.Reasoning = "Advanced scalping: " + strings.Join(reasoning, "; ")
		} else {
			signal.Reasoning = "Advanced scalping: Basic signal conditions met"
		}
	} else {
		// Even without a signal, calculate potential targets for display
		signal.EntryPrice = currentPrice

		atrValue := 0.0
		if len(s.atr) > index && s.atr[index] > 0 {
			atrValue = s.atr[index]
		} else {
			atrValue = currentPrice * 0.008 // 0.8% fallback ATR
		}

		signal.StopLoss = currentPrice - (atrValue * 1.5)
		signal.TakeProfit1 = currentPrice + (atrValue * 2.0)
		signal.TakeProfit2 = currentPrice + (atrValue * 3.5)
		signal.RiskReward = 2.0 / 1.5 // Default ratio based on our ATR multiples

		if len(reasoning) > 0 {
			signal.Reasoning = fmt.Sprintf("No signal (%.2f confidence, %.2f strength): %v", confidence, signalStrength, reasoning)
		} else {
			signal.Reasoning = fmt.Sprintf("No signal: insufficient conditions (conf: %.2f, strength: %.2f)", confidence, signalStrength)
		}
	}

	signal.RiskLevel = s.assessRiskLevel(signal)

	return signal
}

// UpdateSeries implements SeriesUpdater interface
func (s *AdvancedScalpingStrategy) UpdateSeries(series *techan.TimeSeries) {
	s.series = series
	if len(series.Candles) > 0 {
		s.Initialize()
	}
}

// SignalWithSeries implements MultiSymbolStrategy interface
func (s *AdvancedScalpingStrategy) SignalWithSeries(series *techan.TimeSeries, index int) int {
	// Save original state
	originalSeries := s.series
	originalInitialized := s.initialized
	originalLastIndex := s.lastSignalIndex

	// Temporarily use new series. The "no repeat signal on the same bar" guard
	// is tracked per series: one strategy instance serves every symbol in live
	// mode, and the series are usually the same length, so a shared index made
	// one symbol's signal silently suppress another's on the same candle.
	if s.lastSignalBySeries == nil {
		s.lastSignalBySeries = make(map[*techan.TimeSeries]int)
	}
	if last, ok := s.lastSignalBySeries[series]; ok {
		s.lastSignalIndex = last
	} else {
		s.lastSignalIndex = -1
	}
	s.series = series
	s.initialized = false
	s.Initialize()

	// Generate signal
	signal := s.Signal(index)
	s.lastSignalBySeries[series] = s.lastSignalIndex

	// Restore original state
	s.series = originalSeries
	s.initialized = originalInitialized
	s.lastSignalIndex = originalLastIndex

	return signal
}

// GetConfidence returns the confidence level of the last signal
func (s *AdvancedScalpingStrategy) GetConfidence(index int) float64 {
	signal := s.DetailedSignal(index)
	return signal.Confidence
}

// GetEntryTargets returns entry price, stop loss, and take profit levels
func (s *AdvancedScalpingStrategy) GetEntryTargets(index int) (float64, float64, float64, float64) {
	signal := s.DetailedSignal(index)
	return signal.EntryPrice, signal.StopLoss, signal.TakeProfit1, signal.TakeProfit2
}

// GetRiskReward returns the risk/reward ratio for the signal
func (s *AdvancedScalpingStrategy) GetRiskReward(index int) float64 {
	signal := s.DetailedSignal(index)
	return signal.RiskReward
}

// GetRiskLevel returns the risk level of the last signal
func (s *AdvancedScalpingStrategy) assessRiskLevel(signal DetailedSignal) string {
	confidence := signal.Confidence
	riskReward := signal.RiskReward
	if riskReward <= 0 {
		riskReward = 1.0
	}

	if signal.Direction != 0 {
		switch {
		case confidence >= 0.7 && riskReward >= 2.5:
			return "LOW"
		case confidence >= 0.5 && riskReward >= 1.8:
			return "MEDIUM"
		case confidence >= 0.35 && riskReward >= 1.3:
			return "MEDIUM-HIGH"
		default:
			return "HIGH"
		}
	}

	if confidence >= 0.4 {
		return "MEDIUM"
	}
	if confidence >= 0.2 {
		return "MEDIUM-HIGH"
	}
	return "HIGH"
}

func (s *AdvancedScalpingStrategy) GetRiskLevel(index int) string {
	signal := s.DetailedSignal(index)
	return signal.RiskLevel
}

// GetSignalStrength returns the signal strength (same as confidence for this strategy)
func (s *AdvancedScalpingStrategy) GetSignalStrength(index int) float64 {
	signal := s.DetailedSignal(index)
	return signal.SignalStrength
}
