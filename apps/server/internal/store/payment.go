package store

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"food4agent/apps/server/internal/alipay"
	"food4agent/apps/server/internal/model"
	"gorm.io/gorm"
)

type PaymentStore struct {
	db  *gorm.DB
	key string
}

func NewPaymentStore(db *gorm.DB, key string) PaymentStore {
	return PaymentStore{db: db, key: "alipay:" + key}
}

func (s PaymentStore) Get(ctx context.Context) (model.PaymentConfig, error) {
	var row model.PaymentConfig
	err := s.db.WithContext(ctx).First(&row, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.PaymentConfig{PublicURL: "https://food4agent.com", Gateway: alipay.DefaultGateway}, nil
	}
	return row, err
}

func (s PaymentStore) client(row model.PaymentConfig) (*alipay.Client, error) {
	private, err := openSecret(s.key, row.Secret)
	if err != nil {
		return nil, invalid("应用私钥读取失败，请重新填写")
	}
	return alipay.New(row.AppID, private, row.PublicKey, row.Gateway)
}

func (s PaymentStore) Client(ctx context.Context) (*alipay.Client, string, error) {
	row, err := s.Get(ctx)
	if err != nil || row.Secret == "" {
		return nil, "", err
	}
	client, err := s.client(row)
	return client, row.PublicURL, err
}

func (s PaymentStore) Save(ctx context.Context, row model.PaymentConfig, private string) (model.PaymentConfig, error) {
	row.ID = 1
	row.AppID = strings.TrimSpace(row.AppID)
	row.PublicKey = strings.TrimSpace(row.PublicKey)
	row.Gateway = strings.TrimSpace(row.Gateway)
	row.PublicURL = strings.TrimRight(strings.TrimSpace(row.PublicURL), "/")
	u, err := url.Parse(row.PublicURL)
	if err != nil || u.Hostname() == "" || u.Scheme != "https" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return model.PaymentConfig{}, invalid("站点地址必须是无路径的 HTTPS 地址")
	}
	private = strings.TrimSpace(private)
	if private == "" {
		current, err := s.Get(ctx)
		if err != nil {
			return model.PaymentConfig{}, err
		}
		if current.Secret == "" || current.AppID != row.AppID {
			return model.PaymentConfig{}, invalid("首次配置或更换应用时请填写应用私钥")
		}
		row.Secret = current.Secret
	} else {
		row.Secret, err = sealSecret(s.key, private)
		if err != nil {
			return model.PaymentConfig{}, err
		}
	}
	if _, err := s.client(row); err != nil {
		return model.PaymentConfig{}, invalid(err.Error())
	}
	return row, s.db.WithContext(ctx).Save(&row).Error
}
