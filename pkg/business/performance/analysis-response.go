//=============================================================================
//===
//=== Copyright (C) 2025-present Andrea Carboni
//===
//=== This source code is licensed under the Elastic License 2.0 (ELv2) available at:
//=== https://github.com/algotiqa/docs/blob/main/LICENSE.md
//=== By using this file, you agree to the terms and conditions of that license.
//=============================================================================

package performance

import (
	"time"

	"github.com/algotiqa/portfolio-trader/pkg/core"
	"github.com/algotiqa/portfolio-trader/pkg/core/stats"
	"github.com/algotiqa/portfolio-trader/pkg/db"
	"github.com/algotiqa/types"
)

//=============================================================================

type Value struct {
	Total float64 `json:"total"`
	Long  float64 `json:"long"`
	Short float64 `json:"short"`
}

//=============================================================================

func (v *Value) Trunc2d() {
	v.Total = core.Trunc2d(v.Total)
	v.Long  = core.Trunc2d(v.Long)
	v.Short = core.Trunc2d(v.Short)
}

//=============================================================================

type Performance struct {
	Return        Value `json:"return"`
	MaxDrawdown   Value `json:"maxDrawdown"`
	AverageTrade  Value `json:"averageTrade"`
	PercentProfit Value `json:"percentProfit"`
}

//=============================================================================

type Equities struct {
	Time          *[]time.Time `json:"time"`
	GrossEquity   *[]float64   `json:"grossEquity"`
	NetEquity     *[]float64   `json:"netEquity"`
	GrossDrawdown *[]float64   `json:"grossDrawdown"`
	NetDrawdown   *[]float64   `json:"netDrawdown"`
	Trades        int          `json:"trades"`
}

//=============================================================================

type General struct {
	FromDate types.Date `json:"fromDate"`
	ToDate   types.Date `json:"toDate"`
}

//=============================================================================

type Aggregates struct {
	Annual *[]*AnnualAggregate `json:"annual"`
}

//=============================================================================

type AnnualAggregate struct {
	Year          int     `json:"year"`
	GrossReturn   float64 `json:"grossReturn"`
	GrossAvgTrade float64 `json:"grossAvgTrade"`
	GrossWinPerc  float64 `json:"grossWinPerc"`
	NetReturn     float64 `json:"netReturn"`
	NetAvgTrade   float64 `json:"netAvgTrade"`
	NetWinPerc    float64 `json:"netWinPerc"`
	Trades        int     `json:"trades"`
}

//-----------------------------------------------------------------------------

func NewAggregate(tr *db.Trade, cost float64) *AnnualAggregate {
	a := &AnnualAggregate{
		Year         : tr.ExitDate.Year(),
		GrossReturn  : tr.GrossReturnPerContract,
		GrossAvgTrade: 0,
		GrossWinPerc : 0,
		NetReturn    : core.NetReturn(tr.GrossReturnPerContract, cost),
		NetAvgTrade  : 0,
		NetWinPerc   : 0,
		Trades       : 1,
	}

	if a.GrossReturn > 0 {
		a.GrossWinPerc = 1
	}

	if a.NetReturn > 0 {
		a.NetWinPerc = 1
	}

	return a
}

//-----------------------------------------------------------------------------

func (a *AnnualAggregate) addTrade(tr *db.Trade, cost float64) {
	netReturn := core.NetReturn(tr.GrossReturnPerContract, cost)

	a.GrossReturn += tr.GrossReturnPerContract
	a.NetReturn   += netReturn
	a.Trades++

	if tr.GrossReturnPerContract > 0 {
		a.GrossWinPerc++
	}

	if netReturn > 0 {
		a.NetWinPerc++
	}
}

//-----------------------------------------------------------------------------

func (a *AnnualAggregate) consolidate() {
	a.GrossReturn   = core.Trunc2d(a.GrossReturn)
	a.GrossAvgTrade = core.Trunc2d(a.GrossReturn / float64(a.Trades))
	a.GrossWinPerc  = core.Trunc2d(a.GrossWinPerc / float64(a.Trades) * 100)
	a.NetReturn     = core.Trunc2d(a.NetReturn)
	a.NetAvgTrade   = core.Trunc2d(a.NetReturn / float64(a.Trades))
	a.NetWinPerc    = core.Trunc2d(a.NetWinPerc / float64(a.Trades) * 100)
}

//=============================================================================

type TradeDistribution struct {
	SharpeRatioAnnualized Value `json:"sharpeRatioAnnualized"`
	StandardDevAnnualized Value `json:"standardDevAnnualized"`
	LowerTail             Value `json:"lowerTail"`
	UpperTail             Value `json:"upperTail"`
}

//=============================================================================

type Distribution struct {
	Mean        float64          `json:"mean"`
	Median      float64          `json:"median"`
	StandardDev float64          `json:"standardDev"`
	SharpeRatio float64          `json:"sharpeRatio"`
	LowerTail   float64          `json:"lowerTail"`
	UpperTail   float64          `json:"upperTail"`
	Skewness    float64          `json:"skewness"`
	Histogram   *stats.Histogram `json:"histogram"`
}

//=============================================================================

type Distributions struct {
	TradesAllGross    *Distribution `json:"tradesAllGross"`
	TradesAllNet      *Distribution `json:"tradesAllNet"`
	TradesLongGross   *Distribution `json:"tradesLongGross"`
	TradesLongNet     *Distribution `json:"tradesLongNet"`
	TradesShortGross  *Distribution `json:"tradesShortGross"`
	TradesShortNet    *Distribution `json:"tradesShortNet"`
}

//=============================================================================

type RollingInfo struct {
	Trades       Value `json:"trades"`
	GrossReturns Value `json:"grossReturns"`
	NetReturns   Value `json:"netReturns"`
}

//=============================================================================

func (ri *RollingInfo) Trunc2d() {
	ri.Trades      .Trunc2d()
	ri.GrossReturns.Trunc2d()
	ri.NetReturns  .Trunc2d()
}

//=============================================================================

type YoYRolling struct {
	Year int            `json:"year"`
	Data []*RollingInfo `json:"data"`
}

//=============================================================================

type Rolling struct {
	Daily    [7 ] RollingInfo `json:"daily"`
	Monthly  [12] RollingInfo `json:"monthly"`
	DayYoY   [  ]*YoYRolling  `json:"dayYoY"`
	MonthYoY [  ]*YoYRolling  `json:"monthYoY"`
}

//=============================================================================

type LivePeriod struct {
	From *time.Time `json:"from"`
	To   *time.Time `json:"to"`
}

//=============================================================================

type AnalysisResponse struct {
	General       General           `json:"general"`
	TradingSystem *db.TradingSystem `json:"tradingSystem"`
	Gross         Performance       `json:"gross"`
	Net           Performance       `json:"net"`
	AllEquities   *Equities         `json:"allEquities"`
	LongEquities  *Equities         `json:"longEquities"`
	ShortEquities *Equities         `json:"shortEquities"`
	Trades        *[]db.Trade       `json:"trades"`
	Aggregates    Aggregates        `json:"aggregates"`
	Distributions Distributions     `json:"distributions"`
	Rolling       Rolling           `json:"rolling"`
	LivePeriods   []*LivePeriod     `json:"livePeriods"`
}

//=============================================================================
