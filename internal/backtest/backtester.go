// internal/backtest/backtester.go
package backtest

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"okrin-mt5/internal/risk"
	"okrin-mt5/internal/strategy"

	"github.com/sdcoffey/techan"
)

// BacktestResult holds the results of a backtest in a uniform structure
type BacktestResult struct {
	TotalTrades   int
	WinningTrades int
	LosingTrades  int
	WinRate       float64
	TotalProfit   float64
	FinalBalance  float64
	MaxDrawdown   float64
	BestTrade     float64
	WorstTrade    float64
	TradeHistory  []TradeRecord // Each trade's details
}

// TradeRecord holds details for each trade (entry/exit, PnL, etc.)
type TradeRecord struct {
	EntryIndex   int
	ExitIndex    int
	EntryPrice   float64
	ExitPrice    float64
	PnL          float64
	PositionSize float64
	Timestamp    string // Add timestamp for better trade tracking
}

// Backtester runs a strategy on historical data
type Backtester struct {
	Strategy    strategy.Strategy
	Series      *techan.TimeSeries
	RiskManager *risk.Manager
}

// Run executes the backtest and returns the results
func (b *Backtester) Run() BacktestResult {
	result := BacktestResult{}
	var bestTrade, worstTrade float64
	firstTrade := true

	inPosition := false
	var entryIndex int
	var entryPrice float64
	var positionSize float64
	var equity, peakEquity, maxDrawdown float64
	var wins, losses int
	currentOpen := 0 // track open trades for risk

	// Use risk manager's initial equity if present
	if b.RiskManager != nil {
		equity = b.RiskManager.InitialEquity
		peakEquity = b.RiskManager.InitialEquity
		b.RiskManager.CurrentEquity = equity
		b.RiskManager.HighWaterMark = equity
	} else {
		equity = 1000.0 // Default starting equity when no risk manager is provided
		peakEquity = equity
	}

	candles := b.Series.Candles
	for i := 0; i < len(candles); i++ {
		signal := b.Strategy.Signal(i)

		// if signal != 0 {
		// 	candleTime := candles[i].Period.Start.Format(time.RFC3339)
		// 	fmt.Printf("[DEBUG] Signal %d at i=%d time=%s price=%.2f\n",
		// 		signal, i, candleTime, candles[i].ClosePrice.Float())
		// }

		closePrice := candles[i].ClosePrice.Float()

		if !inPosition && signal == 1 {
			// Risk: Only open if allowed
			// if b.RiskManager != nil && !b.RiskManager.AllowOpen(currentOpen) {
			// 	continue
			// }
			// Risk: Position sizing (dummy stopLoss: use 1% below entry for demo)
			positionSize = 1.0
			if b.RiskManager != nil {
				stopLoss := closePrice * 0.99
				positionSize = b.RiskManager.PositionSize(closePrice, stopLoss)
				if positionSize <= 0 {
					continue
				}
			}
			// Enter long
			inPosition = true
			entryIndex = i
			entryPrice = closePrice
			currentOpen++
		} else if inPosition && signal == -1 {
			// Exit long
			// pnl := (closePrice - entryPrice) * positionSize
			// equity += pnl
			// if b.RiskManager != nil {
			// 	b.RiskManager.UpdateEquity(equity)
			// }
			
			if equity > peakEquity {
				peakEquity = equity
			}
			drawdown := peakEquity - equity
			if drawdown > maxDrawdown {
				maxDrawdown = drawdown
			}

			pnl := (closePrice - entryPrice) * positionSize
			equity += pnl

			// Update best and worst trades
			if firstTrade {
				bestTrade = pnl
				worstTrade = pnl
				firstTrade = false
			} else {
				if pnl > bestTrade {
					bestTrade = pnl
				}
				if pnl < worstTrade {
					worstTrade = pnl
				}
			}

			result.TradeHistory = append(result.TradeHistory, TradeRecord{
				EntryIndex:   entryIndex,
				ExitIndex:    i,
				EntryPrice:   entryPrice,
				ExitPrice:    closePrice,
				PnL:          pnl,
				PositionSize: positionSize,
				Timestamp:    candles[i].Period.Start.Format(time.RFC3339),
			})
			if pnl > 0 {
				wins++
				if b.RiskManager != nil {
					b.RiskManager.TradeComplete(true)
				}
			} else {
				losses++
				if b.RiskManager != nil {
					b.RiskManager.TradeComplete(false)
				}
			}
			inPosition = false
			currentOpen--
		}
	}

	// If still in position at the end, close at last candle
	if inPosition {
		lastIdx := len(candles) - 1
		lastPrice := candles[lastIdx].ClosePrice.Float()
		pnl := (lastPrice - entryPrice) * positionSize
		equity += pnl
		if b.RiskManager != nil {
			b.RiskManager.UpdateEquity(equity)
		}
		if equity > peakEquity {
			peakEquity = equity
		}
		drawdown := peakEquity - equity
		if drawdown > maxDrawdown {
			maxDrawdown = drawdown
		}

		// Update best and worst trades
		if firstTrade {
			bestTrade = pnl
			worstTrade = pnl
		} else {
			if pnl > bestTrade {
				bestTrade = pnl
			}
			if pnl < worstTrade {
				worstTrade = pnl
			}
		}

		result.TradeHistory = append(result.TradeHistory, TradeRecord{
			EntryIndex:   entryIndex,
			ExitIndex:    lastIdx,
			EntryPrice:   entryPrice,
			ExitPrice:    lastPrice,
			PnL:          pnl,
			PositionSize: positionSize,
			Timestamp:    candles[lastIdx].Period.Start.Format(time.RFC3339),
		})
		if pnl > 0 {
			wins++
			if b.RiskManager != nil {
				b.RiskManager.TradeComplete(true)
			}
		} else {
			losses++
			if b.RiskManager != nil {
				b.RiskManager.TradeComplete(false)
			}
		}
		inPosition = false
		currentOpen--
	}

	// Set final result metrics
	result.TotalTrades = len(result.TradeHistory)
	result.WinningTrades = wins
	result.LosingTrades = losses
	result.TotalProfit = equity - b.RiskManager.InitialEquity
	result.FinalBalance = equity
	result.MaxDrawdown = maxDrawdown
	result.BestTrade = bestTrade
	result.WorstTrade = worstTrade
	if result.TotalTrades > 0 {
		result.WinRate = float64(wins) / float64(result.TotalTrades)
	}

	return result
}

// ExportTradeHistory exports the trade history to a JSON file
func (b *BacktestResult) ExportTradeHistory(filename string) error {
	jsonData, err := json.MarshalIndent(b.TradeHistory, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal trade history: %w", err)
	}

	err = os.WriteFile(filename, jsonData, 0644)
	if err != nil {
		return fmt.Errorf("failed to write trade history file: %w", err)
	}

	return nil
}
