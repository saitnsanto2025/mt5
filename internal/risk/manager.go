// internal/risk/manager.go
package risk

import (
	"math"
	"log"
)

// Manager enforces position-sizing and drawdown limits with enhanced dynamic capabilities
type Manager struct {
	// Core risk limits
	MaxOpen          int     // max simultaneous trades
	MaxDDPct         float64 // max equity drawdown (e.g. 0.05 = 5%)
	MaxRiskPerTrade  float64 // max % of equity risked per trade (e.g. 0.01 = 1%)
	InitialEquity    float64 // starting equity amount
	CurrentEquity    float64 // current equity amount
	HighWaterMark    float64 // highest equity value reached
	TotalTradesMade  int     // total number of trades executed
	ConsecutiveLoses int     // current streak of losing trades
	MaxConsecLoses   int     // limit on consecutive losing trades

	// Enhanced dynamic sizing parameters
	BaseStakeAmount    float64 // base stake amount for calculations
	BaseStakePercent   float64 // base stake as percentage of balance (0.0-1.0)
	UsePercentStake    bool    // whether to use percentage-based stake calculation
	MinStakeAmount     float64 // minimum stake amount
	MaxStakeAmount     float64 // maximum stake amount
	BaseMultiplier     int     // base multiplier
	MinMultiplier      int     // minimum multiplier
	MaxMultiplier      int     // maximum multiplier
	ConfidenceScaling  float64 // how much confidence affects sizing (0.0-2.0)
	RiskScaling        float64 // how much risk level affects sizing (0.0-2.0)

	// Dynamic risk adjustments
	HighRiskReduction    float64 // reduction factor for high risk signals (0.0-1.0)
	MediumRiskReduction  float64 // reduction factor for medium risk signals (0.0-1.0)
	LowRiskBoost         float64 // boost factor for low risk signals (1.0-2.0)
}

// CurrentDrawdown returns the current drawdown percentage
func (r *Manager) CurrentDrawdown() float64 {
	if r.HighWaterMark == 0 {
		return 0
	}
	return 1 - (r.CurrentEquity / r.HighWaterMark)
}

// UpdateEquity updates current equity and high water mark
func (r *Manager) UpdateEquity(newEquity float64) {
	r.CurrentEquity = newEquity
	if newEquity > r.HighWaterMark {
		r.HighWaterMark = newEquity
	}
}

// PositionSize calculates the appropriate position size based on risk parameters
func (r *Manager) PositionSize(price float64, stopLoss float64) float64 {
	if price <= 0 || stopLoss <= 0 {
		return 0
	}

	// Risk amount in currency
	riskAmount := r.CurrentEquity * r.MaxRiskPerTrade

	// Calculate risk per unit
	riskPerUnit := math.Abs(price - stopLoss)
	if riskPerUnit == 0 {
		return 0
	}

	// Position size in units
	units := riskAmount / riskPerUnit

	return units
}

// DynamicStakeAmount calculates stake amount based on signal confidence and risk level
func (r *Manager) DynamicStakeAmount(signalStrength, confidence float64, riskLevel string) float64 {
	// Validate and sanitize inputs
	if math.IsNaN(confidence) || math.IsInf(confidence, 0) {
		confidence = 0.5 // Default to neutral
	}
	if confidence < 0.0 {
		confidence = 0.0
	}
	if confidence > 1.0 {
		confidence = 1.0
	}
	if math.IsNaN(signalStrength) || math.IsInf(signalStrength, 0) {
		signalStrength = 0.5 // Default to neutral
	}
	if signalStrength < 0.0 {
		signalStrength = 0.0
	}
	if signalStrength > 1.0 {
		signalStrength = 1.0
	}

	// Start with base stake amount (percentage-based or fixed)
	var stakeAmount float64
	if r.UsePercentStake {
		stakeAmount = r.CurrentEquity * r.BaseStakePercent
		log.Printf("📊 Using percentage-based stake: %.2f%% of $%.2f = $%.2f", 
			r.BaseStakePercent*100, r.CurrentEquity, stakeAmount)
	} else {
		stakeAmount = r.BaseStakeAmount
		log.Printf("📊 Using fixed base stake: $%.2f", stakeAmount)
	}

	// Apply confidence scaling (0.5 to 1.5 range for more variation)
	confidenceFactor := 0.5 + (confidence * r.ConfidenceScaling * 0.5)
	if confidenceFactor > 1.5 {
		confidenceFactor = 1.5 // Cap the scaling
	}
	stakeAmount *= confidenceFactor

	// Apply signal strength scaling
	strengthFactor := 0.5 + (signalStrength * 0.5) // Range: 0.5 to 1.0
	stakeAmount *= strengthFactor

	// Apply risk level adjustments
	switch riskLevel {
	case "HIGH":
		stakeAmount *= r.HighRiskReduction
	case "MEDIUM":
		stakeAmount *= r.MediumRiskReduction
	case "LOW":
		stakeAmount *= r.LowRiskBoost
	default:
		// Unknown risk level, treat as MEDIUM
		stakeAmount *= r.MediumRiskReduction
	}

	// Final risk check - ensure stake doesn't exceed risk per trade limit
	maxStakeByRisk := r.CurrentEquity * r.MaxRiskPerTrade
	if stakeAmount > maxStakeByRisk {
		stakeAmount = maxStakeByRisk
	}

	// Ensure within bounds after all calculations
	if stakeAmount < r.MinStakeAmount {
		stakeAmount = r.MinStakeAmount
	}
	if stakeAmount > r.MaxStakeAmount {
		stakeAmount = r.MaxStakeAmount
	}

	return stakeAmount
}

// DynamicMultiplier calculates multiplier based on signal confidence and risk level
// Returns only valid Deriv multipliers: 10, 20, 30, 40, 50
func (r *Manager) DynamicMultiplier(signalStrength, confidence float64, riskLevel string) int {
	// Validate and sanitize inputs
	if math.IsNaN(confidence) || math.IsInf(confidence, 0) {
		confidence = 0.5 // Default to neutral
	}
	if confidence < 0.0 {
		confidence = 0.0
	}
	if confidence > 1.0 {
		confidence = 1.0
	}
	if math.IsNaN(signalStrength) || math.IsInf(signalStrength, 0) {
		signalStrength = 0.5 // Default to neutral
	}
	if signalStrength < 0.0 {
		signalStrength = 0.0
	}
	if signalStrength > 1.0 {
		signalStrength = 1.0
	}

	// Valid Deriv multipliers only
	validMultipliers := []int{10, 20, 30, 40, 50}

	// Calculate combined signal strength (0.0 to 1.0)
	combinedStrength := (signalStrength + confidence) / 2.0

	// Apply risk level adjustments
	switch riskLevel {
	case "HIGH":
		combinedStrength *= 0.6 // Reduce for high risk
	case "MEDIUM":
		combinedStrength *= 0.8 // Slightly reduce for medium risk
	case "LOW":
		combinedStrength *= 1.0 // No reduction for low risk
	default:
		// Unknown risk level, treat as MEDIUM
		combinedStrength *= 0.8
	}

	// Ensure combined strength is within bounds
	if combinedStrength < 0.0 {
		combinedStrength = 0.0
	}
	if combinedStrength > 1.0 {
		combinedStrength = 1.0
	}

	// Map combined strength to valid multiplier index (0-4)
	// 0.0-0.2 -> 10x, 0.2-0.4 -> 20x, 0.4-0.6 -> 30x, 0.6-<0.8 -> 40x, >=0.8 -> 50x
	var multiplierIndex int
	if combinedStrength < 0.2 {
		multiplierIndex = 0 // 10x
	} else if combinedStrength < 0.4 {
		multiplierIndex = 1 // 20x
	} else if combinedStrength < 0.6 {
		multiplierIndex = 2 // 30x
	} else if combinedStrength < 0.8 {
		multiplierIndex = 3 // 40x
	} else {
		multiplierIndex = 4 // 50x (>=0.8)
	}

	return validMultipliers[multiplierIndex]
}

// TradeComplete updates trade statistics
func (r *Manager) TradeComplete(profitable bool) {
	r.TotalTradesMade++

	if profitable {
		r.ConsecutiveLoses = 0
	} else {
		r.ConsecutiveLoses++
	}
}

// AllowOpen tells you if it's OK to open a new trade
func (r *Manager) AllowOpen(currentOpen int) bool {
	currentDD := r.CurrentDrawdown()

	if currentOpen >= r.MaxOpen ||
		currentDD >= r.MaxDDPct ||
		r.ConsecutiveLoses >= r.MaxConsecLoses {
		return false
	}

	return true
}

// BalanceProvider interface allows the risk manager to get current balance
type BalanceProvider interface {
	GetBalance() (float64, error)
}

// RefreshBalance updates the current equity from the balance provider
func (r *Manager) RefreshBalance(provider BalanceProvider) error {
	balance, err := provider.GetBalance()
	if err != nil {
		log.Printf("⚠️ Failed to refresh balance: %v", err)
		return err
	}
	
	oldEquity := r.CurrentEquity
	r.UpdateEquity(balance)
	
	log.Printf("💰 Balance refreshed: $%.2f -> $%.2f", oldEquity, balance)
	return nil
}
