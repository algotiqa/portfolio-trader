//=============================================================================
//===
//=== Copyright (C) 2024-present Andrea Carboni
//===
//=== This source code is licensed under the Elastic License 2.0 (ELv2) available at:
//=== https://github.com/algotiqa/docs/blob/main/LICENSE.md
//=== By using this file, you agree to the terms and conditions of that license.
//=============================================================================

package business

import (
	"time"

	"github.com/algotiqa/core/auth"
	"github.com/algotiqa/core/req"
	"github.com/algotiqa/portfolio-trader/pkg/business/filter"
	"github.com/algotiqa/portfolio-trader/pkg/business/filter/model"
	"github.com/algotiqa/portfolio-trader/pkg/core"
	"github.com/algotiqa/portfolio-trader/pkg/db"
	"gorm.io/gorm"
)

//=============================================================================

func SetTradingFilters(tx *gorm.DB, c *auth.Context, tsId uint, sfr *filter.SetFilterRequest) error {
	ts, err := getTradingSystemAndCheckAccess(tx, c, tsId)
	if err != nil {
		return err
	}

	//--- Validate input

	err = validateFilteringPeriodWithTS(ts, sfr.SamplingType)
	if err != nil {
		return err
	}

	_,err = filter.NewEvaluator(sfr.Filter)
	if err != nil {
		return err
	}

	tf,err := filter.ConvertToDbFilter(sfr.Filter)
	if err != nil {
		return err
	}

	tf.TradingSystemId = tsId

	err = db.SetTradingFilter(tx, tf)
	if err != nil {
		return err
	}

	ts.SamplingType = sfr.SamplingType
	return db.UpdateTradingSystem(tx, ts)
}

//=============================================================================

func RunFilterAnalysis(tx *gorm.DB, c *auth.Context, tsId uint, far *filter.AnalysisRequest) (*filter.AnalysisResponse, error) {
	ts, err := getTradingSystemAndCheckAccess(tx, c, tsId)
	if err != nil {
		return nil, err
	}

	//--- Get filtering config to have a baseline

	baseline,err := getTradingFilter(tx, tsId)
	if err != nil {
		return nil, err
	}

	sampling := ts.SamplingType

	var filters *model.TradingFilter
	if far.Filter == nil {
		filters = baseline
	} else {
		filters = far.Filter

		//--- Validate input

		err = validateFilteringPeriodWithTS(ts, far.SamplingType)
		if err != nil {
			return nil, err
		}

		sampling = far.SamplingType
	}

	//--- Validate input, creating an evaluator

	eval,err := filter.NewEvaluator(filters)
	if err != nil {
		return nil, err
	}

	//--- Get trades

	fromTime, toTime, err := core.CalcSelectedPeriod(&far.Period, time.UTC)
	if err != nil {
		return nil, err
	}

	trades, err := db.FindTradesByTsIdFromTime(tx, ts.Id, fromTime, toTime)
	if err != nil {
		return nil, err
	}

	//--- Run analysis

	res := filter.RunAnalysis(ts, filters, trades, eval, sampling)
	res.Baseline = baseline

	return res, err
}

//=============================================================================

func StartFilterOptimization(tx *gorm.DB, c *auth.Context, tsId uint, oreq *filter.OptimizationRequest) error {
	ts, err := getTradingSystemAndCheckAccess(tx, c, tsId)
	if err != nil {
		return err
	}

	//--- Get location of timezone to shift dates

	loc, err := time.LoadLocation(ts.Timezone)
	if err != nil {
		c.Log.Error("StartFilterOptimization: Bad timezone in trading system", "timezone", ts.Timezone, "error", err)
		return nil
	}

	fromTime, toTime, err := core.CalcSelectedPeriod(oreq.Period, loc)
	if err != nil {
		return err
	}

	trades, err := db.FindTradesByTsIdFromTime(tx, ts.Id, fromTime, toTime)
	if err != nil {
		return err
	}

	err = oreq.Validate()
	if err != nil {
		return err
	}

	c.Log.Info("StartFilterOptimization: Starting optimization", "tsId", ts.Id, "tsName", ts.Name)
	filter.StartOptimization(ts, trades, oreq, fromTime)

	return nil
}

//=============================================================================

func StopFilterOptimization(c *auth.Context, tsId uint) error {
	c.Log.Info("StopFilterOptimization: Stopping optimization", "tsId", tsId)
	err := filter.StopOptimization(tsId)

	return err
}

//=============================================================================

func GetFilterOptimizationInfo(c *auth.Context, tsId uint) (*filter.OptimizationResponse, error) {
	info := filter.GetOptimizationInfo(tsId)
	return filter.NewOptimizationResponse(info), nil
}

//=============================================================================
//===
//=== Private functions
//===
//=============================================================================

func validateFilteringPeriodWithTS(ts *db.TradingSystem, sampling db.SamplingType) error {
	//--- Validate sampling type

	if sampling != db.SamplingTypeWeekly && sampling != db.SamplingTypeMonthly && sampling != db.SamplingTypeRealtime {
		return req.NewBadRequestError("Invalid filtering period: %v", sampling)
	}

	//--- External trading systems cannot be realtime

	if ts.EngineCode == db.EngineCodeExternal && sampling == db.SamplingTypeRealtime {
		return req.NewBadRequestError("External trading systems cannot be realtime")
	}

	if ts.SamplingType != sampling && ts.PortfolioId != nil {
		return req.NewBadRequestError("Cannot change filtering period if the trading system is attached to a portfolio")
	}

	return nil
}

//=============================================================================
