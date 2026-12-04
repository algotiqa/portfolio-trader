//=============================================================================
//===
//=== Copyright (C) 2026-present Andrea Carboni
//===
//=== This source code is licensed under the Elastic License 2.0 (ELv2) available at:
//=== https://github.com/algotiqa/docs/blob/main/LICENSE.md
//=== By using this file, you agree to the terms and conditions of that license.
//=============================================================================

package position

import (
	"math"
	"time"

	"github.com/algotiqa/core/req"
	"github.com/algotiqa/portfolio-trader/pkg/business/filter"
	modelf "github.com/algotiqa/portfolio-trader/pkg/business/filter/model"
	"github.com/algotiqa/portfolio-trader/pkg/business/position/model"
	"github.com/algotiqa/portfolio-trader/pkg/core"
	"github.com/algotiqa/portfolio-trader/pkg/db"
	"github.com/algotiqa/portfolio-trader/pkg/platform"
	"github.com/algotiqa/types"
	"golang.org/x/exp/maps"
)

//=============================================================================

const AtrMaxBackDays = 5

//=============================================================================
//===
//=== AnalysisResponse building
//===
//=============================================================================

func RunAnalysis(ts *db.TradingSystem, curModel, selModel model.PositionModel, trades *[]db.Trade,
				 pos *db.TradingPosition, fil *modelf.TradingFilter, p *db.Portfolio) (*AnalysisResponse,error) {
	res := &AnalysisResponse{}
	res.TradingSystem = buildTradingSystem(ts)
	res.Params        = extractParameters(pos)
	res.ParamSpecs    = buildParamSpecs()
	res.ModelSpecs    = buildModelSpecs()
	res.UsedMargin    = ts.MarginValue

	if pos.MarginOverride != nil {
		res.UsedMargin = *pos.MarginOverride
	}

	unfiltered,err := calcAnalysisResultSet(ts, curModel, selModel, trades, pos, res)
	if err != nil {
		return nil, err
	}

	trades = filter.GetFilteredTrades(ts, fil, trades, p)

	filtered,err := calcAnalysisResultSet(ts, curModel, selModel, trades, pos, res)
	if err != nil {
		return nil, err
	}

	res.Unfiltered       = unfiltered
	res.Filtered         = filtered
	res.CostPerOperation = ts.CostPerOperation

	return res,nil
}

//=============================================================================

func buildTradingSystem(ts *db.TradingSystem) *TradingSystem {
	return &TradingSystem{
		Id  : ts.Id,
		Name: ts.Name,
	}
}

//=============================================================================

func extractParameters(p *db.TradingPosition) *Parameters {
	return &Parameters{
		InitialCapital : &p.InitialCapital,
		MaxTolDrawdPerc: &p.MaxTolDrawdPerc,
		MarginOverride : p.MarginOverride,
		MaxUnits       : &p.MaxUnits,
		RiskPerUnit    : p.RiskPerUnit,
		RiskValue      : p.RiskValue,
	}
}

//=============================================================================

func calcAnalysisResultSet(ts *db.TradingSystem, curModel, selModel model.PositionModel, trades *[]db.Trade,
						   pos *db.TradingPosition, res *AnalysisResponse) (*AnalysisResultSet,error) {
	ars := &AnalysisResultSet{}

	baseline := model.NewFixedUnitModel()

	grossRisk,errG := core.CalcRiskForPosition(pos.RiskPerUnit, pos.RiskValue, trades, 0)
	netRisk,errN   := core.CalcRiskForPosition(pos.RiskPerUnit, pos.RiskValue, trades, ts.CostPerOperation)

	ars.NoLosses  = (errG != nil) || (errN != nil)
	ars.GrossRisk = grossRisk
	ars.NetRisk   = netRisk

	var errC, errS error

	ars.Baseline,_    = calcAnalysisResult(ts, baseline, trades, ars, res)
	ars.Current, errC = calcAnalysisResult(ts, curModel, trades, ars, res)
	ars.Selected,errS = calcAnalysisResult(ts, selModel, trades, ars, res)
	ars.Time          = calcTime(trades)

	if errC != nil {
		return nil, errC
	}

	if errS != nil {
		return nil, errS
	}

	return ars, nil
}

//=============================================================================

func calcAnalysisResult(ts *db.TradingSystem, model model.PositionModel, trades *[]db.Trade,
						ars *AnalysisResultSet, res *AnalysisResponse) (*AnalysisResult,error) {
	if model == nil {
		return nil,nil
	}

	ar := &AnalysisResult{
		Model : NewModel(model.Name(), model.Config()),
	}

	var atrMap map[types.Date]float64
	if model.AtrLen() > 0 {
		data,err := platform.GetLatestDataProductAnalysis(ts.Username, ts.DataProductId,365*100, model.AtrLen(), 1440)
		if err != nil {
			return nil,req.NewServerErrorByError(err)
		}
		atrMap = buildAtrMap(data.BarResults)
	}

	if ! (trades == nil || len(*trades)==0 || ars.NoLosses) {
		cost := res.CostPerOperation

		ar.Gross = calcModelPerformance(model, trades, res,    0, ars.GrossRisk, atrMap, ts.PointValue)
		ar.Net   = calcModelPerformance(model, trades, res, cost, ars.NetRisk,   atrMap, ts.PointValue)
	}

	return ar,nil
}

//=============================================================================

func calcModelPerformance(mod model.PositionModel, trades *[]db.Trade, res *AnalysisResponse, costPerOper float64,
						  risk float64, atrMap map[types.Date]float64, pointValue float64) *ModelPerformance {
	var equity    []float64
	var positions []int
	var err       error

	params := res.Params

	snapshot := &model.TradingSnapshot{
		InitialCapital: *params.InitialCapital,
		CurrentCapital: *params.InitialCapital,
		RiskValue     : risk,
		AtrValue      : 0,
		PointValue    : pointValue,
	}

	mod.PositionInit(snapshot)

	margin := res.UsedMargin
	ruined := false

	for _, trade := range *trades {
		snapshot.AtrValue,err = calcAtr(&trade, atrMap)
		if err != nil {
			return &ModelPerformance{
				Error: err.Error(),
			}
		}

		position := int(mod.PositionFor(snapshot))

		//--- Check if we go above the max allowed position
		if position > *params.MaxUnits {
			position = *params.MaxUnits
		}

		//--- Check if we have enough margin to trade
		if margin * float64(position) >= snapshot.CurrentCapital {
			position = int(snapshot.CurrentCapital / margin)
		}

		currReturn := core.NetReturn(trade.GrossReturnPerContract, costPerOper) * float64(position)
		snapshot.CurrentCapital += currReturn

		equity    = append(equity,    snapshot.CurrentCapital)
		positions = append(positions, position)

		if snapshot.CurrentCapital < margin {
			ruined = true
			break
		}
	}

	drawdownPerc, maxDrawdownPerc, maxDrawdown := core.BuildDrawDownPercentage(&equity)

	if math.Abs(maxDrawdownPerc) >= *params.MaxTolDrawdPerc {
		ruined = true
	}

	finalReturn := snapshot.CurrentCapital - snapshot.InitialCapital
	retOnAcc    := finalReturn * 100 / snapshot.InitialCapital
	ratio       := 0.0

	if maxDrawdownPerc != 0 {
		ratio = -(retOnAcc / maxDrawdownPerc)
	}

	return &ModelPerformance{
		Equity          : equity,
		DrawdownPerc    : *drawdownPerc,
		Positions       : positions,
		Return          : core.Trunc2d(finalReturn),
		MaxDrawdown     : core.Trunc2d(maxDrawdown),
		MaxDrawdownPerc : maxDrawdownPerc,
		ReturnOnAccount : core.Trunc2d(retOnAcc),
		ReturnDrawdRatio: core.Trunc2d(ratio),
		Ruined          : ruined,
	}
}

//=============================================================================

func buildParamSpecs() map[string]any {
	specs := make(map[string]any)

	specs[SpecInitialCapital.Name]  = SpecInitialCapital
	specs[SpecMaxTolDrawdPerc.Name] = SpecMaxTolDrawdPerc
	specs[SpecMarginOverride.Name]  = SpecMarginOverride
	specs[SpecMaxUnits.Name]        = SpecMaxUnits
	specs[SpecRiskPerUnit.Name]     = SpecRiskPerUnit
	specs[SpecRiskValue.Name]       = SpecRiskValue

	return specs
}

//=============================================================================

func buildModelSpecs() map[string]any {
	specs := make(map[string]any)

	maps.Copy[map[string]any](specs, model.NewFixedUnitModel().Specs())
	maps.Copy[map[string]any](specs, model.NewPercentRiskModel().Specs())
	maps.Copy[map[string]any](specs, model.NewPercentVolatilityModel().Specs())
	maps.Copy[map[string]any](specs, model.NewMarketMoneyModel().Specs())

	return specs
}

//=============================================================================

func calcAtr(t *db.Trade, atrMap map[types.Date]float64) (float64,error) {
	if atrMap == nil {
		return 0,nil
	}

	//--- If we need to calculate the position for today, we have to use the ATR value
	//--- of yesterday, because today is not closed yet. This is why we are subtracting 1

	origDate := types.ToDate(t.EntryDate)
	posDate  := origDate.AddDays(-1)

	//--- Look into the past

	for i := 0; i<AtrMaxBackDays; i++ {
		atr, ok := atrMap[posDate]
		if ok {
			return atr,nil
		}

		posDate = posDate.AddDays(-1)
	}

	//--- Not found in the past. Look into the future

	posDate = origDate

	for i := 0; i<AtrMaxBackDays; i++ {
		atr, ok := atrMap[posDate]
		if ok {
			return atr,nil
		}

		posDate = posDate.AddDays(1)
	}

	return 0,req.NewUnprocessableEntityError("missing ATR for date: %v", origDate.String())
}

//=============================================================================

func calcTime(trades *[]db.Trade) []time.Time {
	var res []time.Time

	for _, t := range *trades {
		res = append(res, *t.ExitDate)
	}

	return res
}

//=============================================================================

func buildAtrMap(days []*platform.BarResult) map[types.Date]float64 {
	atrMap := make(map[types.Date]float64)

	for _, br := range days {
		date := types.ToDate(&br.Time)
		atr  := br.Atr
		atrMap[date] = atr
	}

	return atrMap
}

//=============================================================================
