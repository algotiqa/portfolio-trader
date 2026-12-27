//=============================================================================
//===
//=== Copyright (C) 2023-present Andrea Carboni
//===
//=== This source code is licensed under the Elastic License 2.0 (ELv2) available at:
//=== https://github.com/algotiqa/docs/blob/main/LICENSE.md
//=== By using this file, you agree to the terms and conditions of that license.
//=============================================================================

package db

import (
	"strconv"

	"github.com/algotiqa/core/req"
	"gorm.io/gorm"
)

//=============================================================================

func GetPortfolios(tx *gorm.DB, filter map[string]any, offset int, limit int) (*[]Portfolio, error) {
	var list []Portfolio
	res := tx.Where(filter).Offset(offset).Limit(limit).Find(&list)

	if res.Error != nil {
		return nil, req.NewServerErrorByError(res.Error)
	}

	return &list, nil
}

//=============================================================================

func GetPortfolioById(tx *gorm.DB, id uint) (*Portfolio, error) {
	var list []Portfolio
	res := tx.Find(&list, id)

	if res.Error != nil {
		return nil, req.NewServerErrorByError(res.Error)
	}

	if len(list) == 1 {
		return &list[0], nil
	}

	return nil, nil
}

//=============================================================================
// Returns all trading systems that
//  - Do not belong to the given portfolio or are not assigned

func GetAssignableTradingSystems(tx *gorm.DB, username string, portId uint) (*[]TradingSystemAssignable, error) {
	var list []TradingSystemAssignable

	sPortId := strconv.Itoa(int(portId))

	filter := "(trading_system.portfolio_id <> "+ sPortId +" OR trading_system.portfolio_id IS NULL) "+
		"AND trading_system.finalized = 1 AND trading_system.trading = 1 AND trading_system.username='"+ username +"'"

	res := tx.Model(&TradingSystem{}).Select("trading_system.*, " +
		"portfolio.name as portfolio_name, portfolio.account_name, portfolio.account_code").
		Joins("LEFT JOIN portfolio ON trading_system.portfolio_id = portfolio.id").
		Where(filter).Find(&list).Order("trading_system.name")

	if res.Error != nil {
		return nil, req.NewServerErrorByError(res.Error)
	}

	return &list, nil
}

//=============================================================================

func UpdatePortfolio(tx *gorm.DB, p *Portfolio) error {
	return tx.Save(p).Error
}

//=============================================================================

func UpdateAccountInfo(tx *gorm.DB, accountId uint, values map[string]interface{}) error {
	return tx.Model(&Portfolio{}).
		Where("account_id", accountId).
		Updates(values).Error
}

//=============================================================================

func DeletePortfolio(tx *gorm.DB, id uint) error {
	return tx.Delete(&Portfolio{}, id).Error
}

//=============================================================================
