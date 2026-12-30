package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"food4agent/apps/server/internal/model"
	"gorm.io/gorm"
)

const campaignListLimit = 100

var (
	ErrAmountMismatch = errors.New("支付金额不一致")
	ErrNotPaid        = errors.New("订单未付款")
)

type CampaignStore struct {
	db *gorm.DB
}

func NewCampaignStore(db *gorm.DB) CampaignStore {
	return CampaignStore{db: db}
}

func (s CampaignStore) Create(ctx context.Context, row *model.Campaign) error {
	return s.db.WithContext(ctx).Create(row).Error
}

func (s CampaignStore) ListForOwner(ctx context.Context, ownerID uint, page int) ([]model.Campaign, bool, error) {
	const size = 20
	rows := []model.Campaign{}
	err := s.db.WithContext(ctx).Where("owner_id = ?", ownerID).Order("id desc").Offset((page - 1) * size).Limit(size + 1).Find(&rows).Error
	if len(rows) > size {
		return rows[:size], true, err
	}
	return rows, false, err
}

func (s CampaignStore) ByPublicCodeForOwner(ctx context.Context, code string, ownerID uint) (model.Campaign, error) {
	var row model.Campaign
	err := s.db.WithContext(ctx).Where("public_code = ? AND owner_id = ?", code, ownerID).First(&row).Error
	return row, err
}

func (s CampaignStore) ByOutTradeNo(ctx context.Context, outTradeNo string) (model.Campaign, error) {
	var row model.Campaign
	err := s.db.WithContext(ctx).Where("out_trade_no = ?", outTradeNo).First(&row).Error
	return row, err
}

type AdminCampaign struct {
	model.Campaign
	UserID string
}

func (s CampaignStore) List(ctx context.Context) ([]AdminCampaign, error) {
	rows := []AdminCampaign{}
	err := s.db.WithContext(ctx).Table("campaigns").Select("campaigns.*, accounts.user_id").Joins("LEFT JOIN accounts ON accounts.id = campaigns.owner_id").Order("campaigns.id desc").Limit(campaignListLimit).Find(&rows).Error
	return rows, err
}

// MarkPaid 按支付宝订单号把待付款订单标成已付款。重复通知保持已付款。
func (s CampaignStore) MarkPaid(ctx context.Context, outTradeNo, alipayTradeNo string, amountCents int64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row model.Campaign
		err := tx.Where("out_trade_no = ?", outTradeNo).First(&row).Error
		if err != nil {
			return err
		}
		if row.AmountCents != amountCents {
			return ErrAmountMismatch
		}
		if row.Status == model.CampaignPaid {
			if row.AlipayTradeNo != alipayTradeNo {
				return errors.New("支付宝交易号不一致")
			}
			return nil
		}
		now := time.Now()
		return tx.Model(&row).Updates(map[string]any{
			"status":          model.CampaignPaid,
			"alipay_trade_no": alipayTradeNo,
			"paid_at":         now,
		}).Error
	})
}

func (s CampaignStore) UpdateEffect(ctx context.Context, id uint, views, citations int64, note string) error {
	if id == 0 {
		return gorm.ErrRecordNotFound
	}
	var row model.Campaign
	if err := s.db.WithContext(ctx).First(&row, id).Error; err != nil {
		return err
	}
	if row.Status != model.CampaignPaid {
		return ErrNotPaid
	}
	return s.db.WithContext(ctx).Model(&row).Updates(map[string]any{
		"ai_view_count":     views,
		"ai_citation_count": citations,
		"effect_note":       note,
	}).Error
}

func (s CampaignStore) UpdateContact(ctx context.Context, code string, ownerID uint, contactType, contactValue string) error {
	result := s.db.WithContext(ctx).Model(&model.Campaign{}).
		Where("public_code = ? AND owner_id = ? AND status = ?", code, ownerID, model.CampaignPaid).
		Updates(map[string]any{"contact_type": contactType, "contact_value": contactValue})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		if _, err := s.ByPublicCodeForOwner(ctx, code, ownerID); err != nil {
			return err
		}
		return ErrNotPaid
	}
	return nil
}

func (s CampaignStore) UpdateDetails(ctx context.Context, code string, ownerID uint, productName, industry, market, supplement string) error {
	result := s.db.WithContext(ctx).Model(&model.Campaign{}).
		Where("public_code = ? AND owner_id = ?", code, ownerID).
		Updates(map[string]any{
			"product_name": productName,
			"industry":     industry,
			"market":       market,
			"supplement":   supplement,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		if _, err := s.ByPublicCodeForOwner(ctx, code, ownerID); err != nil {
			return err
		}
	}
	return nil
}

func IsUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "unique constraint failed")
}
