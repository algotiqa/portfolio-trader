//=============================================================================
//===
//=== Copyright (C) 2025-present Andrea Carboni
//===
//=== This source code is licensed under the Elastic License 2.0 (ELv2) available at:
//=== https://github.com/algotiqa/docs/blob/main/LICENSE.md
//=== By using this file, you agree to the terms and conditions of that license.
//=============================================================================

package business

import (
	"github.com/algotiqa/core/auth"
	"github.com/algotiqa/core/req"
	"github.com/algotiqa/portfolio-trader/pkg/business/filter"
	"github.com/algotiqa/portfolio-trader/pkg/business/filter/model"
	"github.com/algotiqa/portfolio-trader/pkg/business/position"
	"github.com/algotiqa/portfolio-trader/pkg/db"
	"gorm.io/gorm"
)

//=============================================================================

func getTradingSystemAndCheckAccess(tx *gorm.DB, c *auth.Context, id uint) (*db.TradingSystem, error) {
	ts, err := db.GetTradingSystemById(tx, id)
	if err != nil {
		c.Log.Error("getTradingSystem: Cannot get the trading system", "id", id, "error", err)
		return nil, err
	}

	if ts == nil {
		return nil, req.NewNotFoundError("Trading system was not found: %v", id)
	}

	if !c.Session.IsAdmin() {
		if ts.Username != c.Session.Username {
			return nil, req.NewForbiddenError("Trading system not owned by user: %v", id)
		}
	}

	return ts, nil
}

//=============================================================================

func getTradingFilter(tx *gorm.DB, tsId uint) (*model.TradingFilter,error) {
	dbf, err := db.GetTradingFilterByTsId(tx, tsId)
	if err != nil {
		return nil, err
	}

	fil,err := filter.ConvertFromDbFilter(dbf)
	if err != nil {
		return nil, err
	}

	return fil, nil
}

//=============================================================================

func filterTrades(c *auth.Context, tx *gorm.DB, ts *db.TradingSystem, function string,
				  returnSource string, trades *[]db.Trade) (*[]db.Trade, error) {
	if returnSource == position.ReturnSourceFiltered {
		c.Log.Info(function +": Using filtered data", "tsId", ts.Id, "tsName", ts.Name)

		//--- Get filter config

		fil,errF := getTradingFilter(tx, ts.Id)
		if errF != nil {
			return nil, errF
		}

		//--- Get portfolio

		if ts.PortfolioId == nil || *ts.PortfolioId == 0 {
			return nil, req.NewBadRequestError("Trading system needs to be assigned to a portfolio")
		}

		p,errP := getPortfolio(tx, c, *ts.PortfolioId, function)
		if errP != nil {
			return nil, errP
		}

		trades = filter.GetFilteredTrades(ts, fil, trades, p)
	}

	return trades, nil
}

//=============================================================================
