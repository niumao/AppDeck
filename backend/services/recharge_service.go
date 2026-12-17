package services

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"appdeck/config"
	"appdeck/database"
	"appdeck/ent"
	"appdeck/ent/globalrechargepackage"
	"appdeck/ent/planset"
	"appdeck/ent/predicate"
	"appdeck/ent/rechargeorder"
	"appdeck/ent/user"
	"appdeck/models"

	"github.com/google/uuid"
	"github.com/skip2/go-qrcode"
)

// RechargeService 充值服务
type RechargeService struct {
	balanceService *BalanceService
	mchID          string
	mchAPIKey      string
	appID          string
	notifyURL      string
	baseURL        string
}

// WechatPayUnifiedOrderRequest 微信统一下单请求
type WechatPayUnifiedOrderRequest struct {
	XMLName        xml.Name `xml:"xml"`
	AppID          string   `xml:"appid"`
	MchID          string   `xml:"mch_id"`
	NonceStr       string   `xml:"nonce_str"`
	Sign           string   `xml:"sign"`
	Body           string   `xml:"body"`
	OutTradeNo     string   `xml:"out_trade_no"`
	TotalFee       int      `xml:"total_fee"`
	SpbillCreateIP string   `xml:"spbill_create_ip"`
	NotifyURL      string   `xml:"notify_url"`
	TradeType      string   `xml:"trade_type"`
	ProductID      string   `xml:"product_id"`
}

// WechatPayUnifiedOrderResponse 微信统一下单响应
type WechatPayUnifiedOrderResponse struct {
	XMLName    xml.Name `xml:"xml"`
	ReturnCode string   `xml:"return_code"`
	ReturnMsg  string   `xml:"return_msg"`
	ResultCode string   `xml:"result_code"`
	ErrCode    string   `xml:"err_code"`
	ErrCodeDes string   `xml:"err_code_des"`
	PrepayID   string   `xml:"prepay_id"`
	CodeURL    string   `xml:"code_url"`
}

// WechatPayNotify 微信支付回调
type WechatPayNotify struct {
	XMLName       xml.Name `xml:"xml"`
	ReturnCode    string   `xml:"return_code"`
	ReturnMsg     string   `xml:"return_msg"`
	AppID         string   `xml:"appid"`
	MchID         string   `xml:"mch_id"`
	NonceStr      string   `xml:"nonce_str"`
	Sign          string   `xml:"sign"`
	ResultCode    string   `xml:"result_code"`
	OpenID        string   `xml:"openid"`
	IsSubscribe   string   `xml:"is_subscribe"`
	TradeType     string   `xml:"trade_type"`
	BankType      string   `xml:"bank_type"`
	TotalFee      int      `xml:"total_fee"`
	CashFee       string   `xml:"cash_fee"` // CDATA 包装，用 string 解析
	FeeType       string   `xml:"fee_type"`
	TransactionID string   `xml:"transaction_id"`
	OutTradeNo    string   `xml:"out_trade_no"`
	TimeEnd       string   `xml:"time_end"`
}

// CreateOrderResult 创建订单结果
type CreateOrderResult struct {
	OrderNo   string    `json:"orderNo"`
	QRCodeURL string    `json:"qrCodeUrl"`
	Amount    int       `json:"amount"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// WechatPayJSAPIOrderRequest JSAPI 下单请求
type WechatPayJSAPIOrderRequest struct {
	XMLName        xml.Name `xml:"xml"`
	AppID          string   `xml:"appid"`
	MchID          string   `xml:"mch_id"`
	NonceStr       string   `xml:"nonce_str"`
	Sign           string   `xml:"sign"`
	Body           string   `xml:"body"`
	OutTradeNo     string   `xml:"out_trade_no"`
	TotalFee       int      `xml:"total_fee"`
	SpbillCreateIP string   `xml:"spbill_create_ip"`
	NotifyURL      string   `xml:"notify_url"`
	TradeType      string   `xml:"trade_type"`
	OpenID         string   `xml:"openid"`
}

// JSAPIPayParams 返回给前端的 JSAPI 支付参数
type JSAPIPayParams struct {
	AppID     string `json:"app_id"`
	TimeStamp string `json:"time_stamp"`
	NonceStr  string `json:"nonce_str"`
	Package   string `json:"package"`
	SignType  string `json:"sign_type"`
	PaySign   string `json:"pay_sign"`
}

// CreateOrderJSAPIResult JSAPI 订单创建结果
type CreateOrderJSAPIResult struct {
	OrderNo   string          `json:"order_no"`
	Amount    int             `json:"amount"`
	ExpiresAt time.Time       `json:"expires_at"`
	PayParams *JSAPIPayParams `json:"jsapi_params"`
}

// NewRechargeService 创建充值服务
func NewRechargeService(cfg *config.Config) *RechargeService {
	return &RechargeService{
		balanceService: NewBalanceService(),
		mchID:          cfg.WeChat.MchID,
		mchAPIKey:      cfg.WeChat.MchAPIKey,
		appID:          cfg.WeChat.AppID,
		notifyURL:      cfg.WeChat.PayNotifyURL,
		baseURL:        cfg.Server.BaseURL,
	}
}

// GetPackages 获取充值套餐列表（仅活跃）
func (s *RechargeService) GetPackages() ([]*ent.GlobalRechargePackage, error) {
	return database.DB.GlobalRechargePackage.Query().
		Where(globalrechargepackage.Status(1)).
		Order(ent.Asc(globalrechargepackage.FieldSortOrder)).
		All(context.Background())
}

// GetPackageByID 根据ID获取套餐
func (s *RechargeService) GetPackageByID(id string) (*ent.GlobalRechargePackage, error) {
	return database.DB.GlobalRechargePackage.Get(context.Background(), id)
}

// CreateOrder 创建充值订单
func (s *RechargeService) CreateOrder(userID, packageID, clientIP string) (*CreateOrderResult, error) {
	ctx := context.Background()
	// 获取套餐信息
	pkg, err := s.GetPackageByID(packageID)
	if err != nil {
		return nil, fmt.Errorf("套餐不存在")
	}

	if pkg.Status != 1 {
		return nil, fmt.Errorf("套餐已下架")
	}

	// 生成订单号
	orderNo := fmt.Sprintf("R%s%s", time.Now().Format("20060102150405"), uuid.New().String()[:8])
	expiresAt := time.Now().Add(10 * time.Minute)

	// 调用微信支付创建预支付订单（返回 weixin:// URL）
	wechatURL, err := s.createWechatPayOrder(orderNo, pkg.Name, pkg.PriceCents, clientIP)
	if err != nil {
		return nil, fmt.Errorf("创建支付订单失败: %w", err)
	}

	// 将微信URL转换为二维码Base64图片
	qrCodeDataURL, err := s.generateQRCodeBase64(wechatURL)
	if err != nil {
		return nil, fmt.Errorf("生成二维码失败: %w", err)
	}

	// 保存订单到数据库（存储原始微信URL）
	_, err = database.DB.RechargeOrder.Create().
		SetUserID(userID).
		SetOrderNo(orderNo).
		SetPackageID(pkg.ID).
		SetPackageName(pkg.Name).
		SetAmountCents(pkg.PriceCents).
		SetBonusCents(pkg.BonusCents).
		SetTotalCreditCents(pkg.PriceCents + pkg.BonusCents).
		SetStatus(models.RechargeOrderStatusPending).
		SetQrCodeURL(wechatURL). // 存储原始URL
		SetExpiresAt(expiresAt).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("保存订单失败: %w", err)
	}

	return &CreateOrderResult{
		OrderNo:   orderNo,
		QRCodeURL: qrCodeDataURL, // 返回Base64图片给客户端
		Amount:    pkg.PriceCents,
		ExpiresAt: expiresAt,
	}, nil
}

// CreateOrderJSAPI 创建 JSAPI 充值订单
func (s *RechargeService) CreateOrderJSAPI(userID, packageID, openID, clientIP string) (*CreateOrderJSAPIResult, error) {
	ctx := context.Background()
	// 获取套餐信息
	pkg, err := s.GetPackageByID(packageID)
	if err != nil {
		return nil, fmt.Errorf("套餐不存在")
	}

	if pkg.Status != 1 {
		return nil, fmt.Errorf("套餐已下架")
	}

	if openID == "" {
		return nil, fmt.Errorf("缺少 OpenID")
	}

	// 生成订单号
	orderNo := fmt.Sprintf("R%s%s", time.Now().Format("20060102150405"), uuid.New().String()[:8])
	expiresAt := time.Now().Add(10 * time.Minute)

	// 调用微信支付创建 JSAPI 预支付订单
	prepayID, err := s.createWechatPayOrderJSAPI(orderNo, pkg.Name, pkg.PriceCents, openID, clientIP)
	if err != nil {
		return nil, fmt.Errorf("创建支付订单失败: %w", err)
	}

	// 生成 JSAPI 支付参数
	payParams := s.generateJSAPIPayParams(prepayID)

	// 保存订单到数据库
	_, err = database.DB.RechargeOrder.Create().
		SetUserID(userID).
		SetOrderNo(orderNo).
		SetPackageID(pkg.ID).
		SetPackageName(pkg.Name).
		SetAmountCents(pkg.PriceCents).
		SetBonusCents(pkg.BonusCents).
		SetTotalCreditCents(pkg.PriceCents + pkg.BonusCents).
		SetStatus(models.RechargeOrderStatusPending).
		SetQrCodeURL(""). // JSAPI 不需要二维码
		SetExpiresAt(expiresAt).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("保存订单失败: %w", err)
	}

	return &CreateOrderJSAPIResult{
		OrderNo:   orderNo,
		Amount:    pkg.PriceCents,
		ExpiresAt: expiresAt,
		PayParams: payParams,
	}, nil
}

// CreateTenantOrder 创建租户套餐订单
func (s *RechargeService) CreateTenantOrder(userID, tenantID, planSetID string, plan *ent.BillingPlan, clientIP string) (*CreateOrderResult, error) {
	ctx := context.Background()
	// Validate plan type
	if plan.Type != "package" {
		return nil, fmt.Errorf("计费方案类型错误")
	}

	// Get the plan set's standard plan for rate snapshot
	ps, err := database.DB.PlanSet.Query().
		Where(planset.ID(planSetID)).
		WithStandardPlan().
		Only(ctx)
	if err != nil || ps.Edges.StandardPlan == nil {
		return nil, fmt.Errorf("计费方案集配置错误")
	}

	// Generate order number (reuse existing logic)
	orderNo := fmt.Sprintf("R%s%s", time.Now().Format("20060102150405"), uuid.New().String()[:8])
	expiresAt := time.Now().Add(30 * time.Minute)

	// Call WeChat Pay to create native order
	wechatURL, err := s.createWechatPayOrder(orderNo, plan.Name, plan.PriceCents, clientIP)
	if err != nil {
		return nil, fmt.Errorf("创建支付订单失败: %w", err)
	}

	// Convert WeChat URL to QR code Base64 image
	qrCodeDataURL, err := s.generateQRCodeBase64(wechatURL)
	if err != nil {
		return nil, fmt.Errorf("生成二维码失败: %w", err)
	}

	// Create order in database
	_, err = database.DB.RechargeOrder.Create().
		SetUserID(userID).
		SetOrderNo(orderNo).
		SetPackageID(plan.ID).
		SetPackageName(plan.Name).
		SetAmountCents(plan.PriceCents).
		SetBonusCents(0).
		SetTotalCreditCents(plan.PriceCents).
		SetStatus(models.RechargeOrderStatusPending).
		SetScope("tenant").
		SetTenantID(tenantID).
		SetPlanSetID(planSetID).
		SetPlanID(plan.ID).
		SetStandardRateSnapshot(ps.Edges.StandardPlan.Rate).
		SetStandardUnitSnapshot(ps.Edges.StandardPlan.Unit).
		SetMinutesCredited(plan.GivesMinutes).
		SetMinutesRemaining(0). // will be set on payment
		SetRealCents(plan.PriceCents).
		SetRealCentsRemaining(0). // not applicable for tenant orders
		SetQrCodeURL(wechatURL).  // store original WeChat URL
		SetExpiresAt(expiresAt).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("保存订单失败: %w", err)
	}

	return &CreateOrderResult{
		OrderNo:   orderNo,
		QRCodeURL: qrCodeDataURL, // return Base64 image to client
		Amount:    plan.PriceCents,
		ExpiresAt: expiresAt,
	}, nil
}

// CreateTenantOrderJSAPI 创建租户套餐订单 (JSAPI)
func (s *RechargeService) CreateTenantOrderJSAPI(userID, tenantID, planSetID string, plan *ent.BillingPlan, openID, clientIP string) (*CreateOrderJSAPIResult, error) {
	ctx := context.Background()
	// Validate plan type
	if plan.Type != "package" {
		return nil, fmt.Errorf("计费方案类型错误")
	}

	if openID == "" {
		return nil, fmt.Errorf("缺少 OpenID")
	}

	// Get the plan set's standard plan for rate snapshot
	ps, err := database.DB.PlanSet.Query().
		Where(planset.ID(planSetID)).
		WithStandardPlan().
		Only(ctx)
	if err != nil || ps.Edges.StandardPlan == nil {
		return nil, fmt.Errorf("计费方案集配置错误")
	}

	// Generate order number
	orderNo := fmt.Sprintf("R%s%s", time.Now().Format("20060102150405"), uuid.New().String()[:8])
	expiresAt := time.Now().Add(30 * time.Minute)

	// Call WeChat Pay to create JSAPI prepay order
	prepayID, err := s.createWechatPayOrderJSAPI(orderNo, plan.Name, plan.PriceCents, openID, clientIP)
	if err != nil {
		return nil, fmt.Errorf("创建支付订单失败: %w", err)
	}

	// Generate JSAPI pay parameters
	payParams := s.generateJSAPIPayParams(prepayID)

	// Create order in database
	_, err = database.DB.RechargeOrder.Create().
		SetUserID(userID).
		SetOrderNo(orderNo).
		SetPackageID(plan.ID).
		SetPackageName(plan.Name).
		SetAmountCents(plan.PriceCents).
		SetBonusCents(0).
		SetTotalCreditCents(plan.PriceCents).
		SetStatus(models.RechargeOrderStatusPending).
		SetScope("tenant").
		SetTenantID(tenantID).
		SetPlanSetID(planSetID).
		SetPlanID(plan.ID).
		SetStandardRateSnapshot(ps.Edges.StandardPlan.Rate).
		SetStandardUnitSnapshot(ps.Edges.StandardPlan.Unit).
		SetMinutesCredited(plan.GivesMinutes).
		SetMinutesRemaining(0). // will be set on payment
		SetRealCents(plan.PriceCents).
		SetRealCentsRemaining(0). // not applicable for tenant orders
		SetQrCodeURL("").         // JSAPI doesn't need QR code
		SetExpiresAt(expiresAt).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("保存订单失败: %w", err)
	}

	return &CreateOrderJSAPIResult{
		OrderNo:   orderNo,
		Amount:    plan.PriceCents,
		ExpiresAt: expiresAt,
		PayParams: payParams,
	}, nil
}

// createWechatPayOrderJSAPI 调用微信支付统一下单接口 (JSAPI)
func (s *RechargeService) createWechatPayOrderJSAPI(orderNo, body string, totalFee int, openID, clientIP string) (string, error) {
	nonceStr := uuid.New().String()[:32]

	// 构建请求参数
	params := map[string]string{
		"appid":            s.appID,
		"mch_id":           s.mchID,
		"nonce_str":        nonceStr,
		"body":             body,
		"out_trade_no":     orderNo,
		"total_fee":        fmt.Sprintf("%d", totalFee),
		"spbill_create_ip": clientIP,
		"notify_url":       s.notifyURL,
		"trade_type":       "JSAPI",
		"openid":           openID,
	}

	// 生成签名
	sign := s.generateSign(params)

	// 构建XML请求
	req := &WechatPayJSAPIOrderRequest{
		AppID:          s.appID,
		MchID:          s.mchID,
		NonceStr:       nonceStr,
		Sign:           sign,
		Body:           body,
		OutTradeNo:     orderNo,
		TotalFee:       totalFee,
		SpbillCreateIP: clientIP,
		NotifyURL:      s.notifyURL,
		TradeType:      "JSAPI",
		OpenID:         openID,
	}

	xmlData, err := xml.Marshal(req)
	if err != nil {
		return "", err
	}

	// 发送请求
	resp, err := http.Post(
		"https://api.mch.weixin.qq.com/pay/unifiedorder",
		"application/xml",
		strings.NewReader(string(xmlData)),
	)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	// 解析响应
	var result WechatPayUnifiedOrderResponse
	if err := xml.Unmarshal(respBody, &result); err != nil {
		fmt.Printf("微信支付响应解析失败: %s, 原始响应: %s\n", err.Error(), string(respBody))
		return "", err
	}

	fmt.Printf("微信支付JSAPI响应: ReturnCode=%s, ReturnMsg=%s, ResultCode=%s, ErrCode=%s, ErrCodeDes=%s, PrepayID=%s\n",
		result.ReturnCode, result.ReturnMsg, result.ResultCode, result.ErrCode, result.ErrCodeDes, result.PrepayID)

	if result.ReturnCode != "SUCCESS" {
		return "", fmt.Errorf("微信支付错误: %s", result.ReturnMsg)
	}

	if result.ResultCode != "SUCCESS" {
		return "", fmt.Errorf("微信支付错误: %s - %s", result.ErrCode, result.ErrCodeDes)
	}

	return result.PrepayID, nil
}

// generateJSAPIPayParams 生成 JSAPI 支付参数
func (s *RechargeService) generateJSAPIPayParams(prepayID string) *JSAPIPayParams {
	timeStamp := fmt.Sprintf("%d", time.Now().Unix())
	nonceStr := uuid.New().String()[:32]
	packageStr := fmt.Sprintf("prepay_id=%s", prepayID)

	// 构建签名参数
	params := map[string]string{
		"appId":     s.appID,
		"timeStamp": timeStamp,
		"nonceStr":  nonceStr,
		"package":   packageStr,
		"signType":  "MD5",
	}

	// 生成签名
	paySign := s.generateSign(params)

	return &JSAPIPayParams{
		AppID:     s.appID,
		TimeStamp: timeStamp,
		NonceStr:  nonceStr,
		Package:   packageStr,
		SignType:  "MD5",
		PaySign:   paySign,
	}
}

// generateQRCodeBase64 生成二维码Base64图片
func (s *RechargeService) generateQRCodeBase64(content string) (string, error) {
	// 生成256x256的二维码PNG图片
	png, err := qrcode.Encode(content, qrcode.Medium, 256)
	if err != nil {
		return "", fmt.Errorf("生成二维码失败: %w", err)
	}

	// 转换为Base64 Data URL
	base64Str := base64.StdEncoding.EncodeToString(png)
	dataURL := fmt.Sprintf("data:image/png;base64,%s", base64Str)

	return dataURL, nil
}

// createWechatPayOrder 调用微信支付统一下单接口
func (s *RechargeService) createWechatPayOrder(orderNo, body string, totalFee int, clientIP string) (string, error) {
	nonceStr := uuid.New().String()[:32]

	// 构建请求参数
	params := map[string]string{
		"appid":            s.appID,
		"mch_id":           s.mchID,
		"nonce_str":        nonceStr,
		"body":             body,
		"out_trade_no":     orderNo,
		"total_fee":        fmt.Sprintf("%d", totalFee),
		"spbill_create_ip": clientIP,
		"notify_url":       s.notifyURL,
		"trade_type":       "NATIVE",
		"product_id":       orderNo,
	}

	// 生成签名
	sign := s.generateSign(params)

	// 构建XML请求
	req := &WechatPayUnifiedOrderRequest{
		AppID:          s.appID,
		MchID:          s.mchID,
		NonceStr:       nonceStr,
		Sign:           sign,
		Body:           body,
		OutTradeNo:     orderNo,
		TotalFee:       totalFee,
		SpbillCreateIP: clientIP,
		NotifyURL:      s.notifyURL,
		TradeType:      "NATIVE",
		ProductID:      orderNo,
	}

	xmlData, err := xml.Marshal(req)
	if err != nil {
		return "", err
	}

	// 发送请求
	resp, err := http.Post(
		"https://api.mch.weixin.qq.com/pay/unifiedorder",
		"application/xml",
		strings.NewReader(string(xmlData)),
	)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	// 解析响应
	var result WechatPayUnifiedOrderResponse
	if err := xml.Unmarshal(respBody, &result); err != nil {
		fmt.Printf("微信支付响应解析失败: %s, 原始响应: %s\n", err.Error(), string(respBody))
		return "", err
	}

	fmt.Printf("微信支付响应: ReturnCode=%s, ReturnMsg=%s, ResultCode=%s, ErrCode=%s, ErrCodeDes=%s\n",
		result.ReturnCode, result.ReturnMsg, result.ResultCode, result.ErrCode, result.ErrCodeDes)

	if result.ReturnCode != "SUCCESS" {
		return "", fmt.Errorf("微信支付错误: %s", result.ReturnMsg)
	}

	if result.ResultCode != "SUCCESS" {
		return "", fmt.Errorf("微信支付错误: %s - %s", result.ErrCode, result.ErrCodeDes)
	}

	return result.CodeURL, nil
}

// PollOrderStatus 轮询订单状态
func (s *RechargeService) PollOrderStatus(orderNo string) (*ent.RechargeOrder, error) {
	return database.DB.RechargeOrder.Query().Where(rechargeorder.OrderNo(orderNo)).Only(context.Background())
}

// ProcessPaymentCallback 处理微信支付回调
func (s *RechargeService) ProcessPaymentCallback(notify *WechatPayNotify) error {
	ctx := context.Background()
	// 验证签名
	if !s.verifyNotifySign(notify) {
		return fmt.Errorf("签名验证失败")
	}

	// Atomically lock order row, check status, and mark paid to prevent double crediting
	var order *ent.RechargeOrder
	var alreadyProcessed bool

	if err := ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
		locked, err := tx.RechargeOrder.Query().
			Where(rechargeorder.OrderNo(notify.OutTradeNo)).
			ForUpdate().
			Only(ctx)
		if err != nil {
			return fmt.Errorf("订单不存在: %w", err)
		}

		if locked.Status != models.RechargeOrderStatusPending {
			alreadyProcessed = true
			order = locked
			return nil
		}

		if notify.TotalFee != locked.AmountCents {
			return fmt.Errorf("金额不匹配")
		}

		now := time.Now()
		updated, err := locked.Update().
			SetStatus(models.RechargeOrderStatusPaid).
			SetWxTransactionID(notify.TransactionID).
			SetPaidAt(now).
			Save(ctx)
		if err != nil {
			return err
		}
		order = updated
		return nil
	}); err != nil {
		return err
	}

	if alreadyProcessed {
		return nil
	}

	// Handle balance crediting based on order scope
	if order.Scope == "tenant" {
		// Tenant package: add minutes to tenant balance
		if order.TenantID == nil {
			return fmt.Errorf("tenant order missing tenant_id")
		}
		tenantBalanceService := NewTenantBalanceService()

		if err := ent.WithTx(ctx, database.DB, func(tx *ent.Tx) error {
			if err := tenantBalanceService.AddMinutes(tx, ctx, order.UserID, *order.TenantID, order.MinutesCredited, order.ID); err != nil {
				log.Printf("Error adding tenant minutes: %v", err)
				return fmt.Errorf("增加租户时间失败: %w", err)
			}

			// Set minutes_remaining on the order
			if _, err := tx.RechargeOrder.UpdateOneID(order.ID).
				SetMinutesRemaining(order.MinutesCredited).
				Save(ctx); err != nil {
				return fmt.Errorf("更新订单minutes_remaining失败: %w", err)
			}

			// Create balance_log entry for tenant recharge so it appears in admin Balance History
			builder := tx.BalanceLog.Create().
				SetUserID(order.UserID).
				SetType(models.BalanceLogTypeRecharge).
				SetScope("tenant").
				SetAmountCents(order.AmountCents).
				SetDeltaMinutes(order.MinutesCredited).
				SetOrderID(order.ID).
				SetRemark(fmt.Sprintf("租户充值%d分钟", order.MinutesCredited))
			if order.TenantID != nil {
				builder = builder.SetTenantID(*order.TenantID)
			}
			if _, err := builder.Save(ctx); err != nil {
				return fmt.Errorf("创建余额日志失败: %w", err)
			}

			return nil
		}); err != nil {
			return err
		}

		// Push balance_update to client if there's an active session
		s.PushBalanceUpdateToActiveDevices(order.UserID)
	} else {
		// Global package: add real + bonus balance
		if err := s.balanceService.AddBalanceSplit(
			order.UserID,
			order.AmountCents,
			order.BonusCents,
			&order.ID,
			models.BalanceLogTypeRecharge,
			fmt.Sprintf("充值%d分（含赠送%d分）", order.TotalCreditCents, order.BonusCents),
		); err != nil {
			return fmt.Errorf("增加余额失败: %w", err)
		}

		// Set real_cents and real_cents_remaining on the order
		database.DB.RechargeOrder.UpdateOneID(order.ID).
			SetScope("global").
			SetRealCents(order.AmountCents).
			SetRealCentsRemaining(order.AmountCents).
			Save(ctx)

		// Push balance_update to client if there's an active session
		s.PushBalanceUpdateToActiveDevices(order.UserID)
	}

	// 更新用户累计充值金额
	database.DB.User.UpdateOneID(order.UserID).AddTotalRechargeAmount(order.AmountCents).Save(ctx)

	return nil
}

// generateSign 生成签名
func (s *RechargeService) generateSign(params map[string]string) string {
	// 按键名排序
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	// 拼接字符串
	var buf strings.Builder
	for _, k := range keys {
		if params[k] != "" {
			buf.WriteString(k)
			buf.WriteString("=")
			buf.WriteString(params[k])
			buf.WriteString("&")
		}
	}
	buf.WriteString("key=")
	buf.WriteString(s.mchAPIKey)

	// 调试：打印待签名字符串（隐藏 key）
	debugStr := buf.String()
	keyIdx := strings.LastIndex(debugStr, "&key=")
	if keyIdx > 0 {
		fmt.Printf("[WeChat Callback] 待签名字符串: %s&key=***\n", debugStr[:keyIdx])
	}

	// MD5加密
	hash := md5.Sum([]byte(buf.String()))
	return strings.ToUpper(hex.EncodeToString(hash[:]))
}

// verifyNotifySign 验证回调签名
func (s *RechargeService) verifyNotifySign(notify *WechatPayNotify) bool {
	params := map[string]string{
		"appid":          notify.AppID,
		"mch_id":         notify.MchID,
		"nonce_str":      notify.NonceStr,
		"result_code":    notify.ResultCode,
		"return_code":    notify.ReturnCode,
		"openid":         notify.OpenID,
		"is_subscribe":   notify.IsSubscribe,
		"trade_type":     notify.TradeType,
		"bank_type":      notify.BankType,
		"total_fee":      fmt.Sprintf("%d", notify.TotalFee),
		"cash_fee":       notify.CashFee, // 已经是 string
		"fee_type":       notify.FeeType,
		"transaction_id": notify.TransactionID,
		"out_trade_no":   notify.OutTradeNo,
		"time_end":       notify.TimeEnd,
	}

	// 调试：打印所有参数
	fmt.Printf("[WeChat Callback] 签名参数:\n")
	for k, v := range params {
		fmt.Printf("  %s = %s\n", k, v)
	}

	sign := s.generateSign(params)
	fmt.Printf("[WeChat Callback] 签名验证: 计算签名=%s, 回调签名=%s\n", sign, notify.Sign)
	return sign == notify.Sign
}

// CancelExpiredOrders 取消过期订单
func (s *RechargeService) CancelExpiredOrders() error {
	_, err := database.DB.RechargeOrder.Update().
		Where(rechargeorder.Status(models.RechargeOrderStatusPending), rechargeorder.ExpiresAtLT(time.Now())).
		SetStatus(models.RechargeOrderStatusCancelled).
		Save(context.Background())
	return err
}

// GetUserOrders 获取用户订单列表
func (s *RechargeService) GetUserOrders(userID string, page, pageSize int) ([]*ent.RechargeOrder, int64, error) {
	ctx := context.Background()
	query := database.DB.RechargeOrder.Query().Where(rechargeorder.UserID(userID))

	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	orders, err := query.Order(ent.Desc(rechargeorder.FieldCreatedAt)).Offset(offset).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, 0, err
	}

	return orders, int64(total), nil
}

// --- 管理端方法 ---

// GetAllOrders 获取所有订单（管理端）
func (s *RechargeService) GetAllOrders(page, pageSize int, status *int) ([]*ent.RechargeOrder, int64, error) {
	ctx := context.Background()
	query := database.DB.RechargeOrder.Query()
	if status != nil {
		query = query.Where(rechargeorder.Status(*status))
	}

	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	orders, err := query.Order(ent.Desc(rechargeorder.FieldCreatedAt)).Offset(offset).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, 0, err
	}

	return orders, int64(total), nil
}

// parseFilterDate parses an admin-UI date filter ("YYYY-MM-DD" or RFC3339).
// Returns ok=false if the string doesn't parse, so callers can skip the filter.
func parseFilterDate(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

// GetAllOrdersV2 获取所有订单（管理端，支持更多过滤条件）
func (s *RechargeService) GetAllOrdersV2(page, limit int, search, userID string, status *int, dateFrom, dateTo string) ([]models.RechargeOrderWithUser, int64, error) {
	ctx := context.Background()
	query := database.DB.RechargeOrder.Query()

	if status != nil {
		query = query.Where(rechargeorder.Status(*status))
	}
	if userID != "" {
		query = query.Where(rechargeorder.UserID(userID))
	}
	if search != "" {
		matchingUserIDs, _ := database.DB.User.Query().
			Where(user.NicknameContains(search)).
			IDs(ctx)
		preds := []predicate.RechargeOrder{
			rechargeorder.OrderNoContains(search),
			rechargeorder.PackageNameContains(search),
		}
		if len(matchingUserIDs) > 0 {
			preds = append(preds, rechargeorder.UserIDIn(matchingUserIDs...))
		}
		query = query.Where(rechargeorder.Or(preds...))
	}
	if t, ok := parseFilterDate(dateFrom); ok {
		query = query.Where(rechargeorder.CreatedAtGTE(t))
	}
	if t, ok := parseFilterDate(dateTo); ok {
		query = query.Where(rechargeorder.CreatedAtLTE(t))
	}

	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	orders, err := query.Order(ent.Desc(rechargeorder.FieldCreatedAt)).Offset(offset).Limit(limit).All(ctx)
	if err != nil {
		return nil, 0, err
	}

	return s.attachUserInfo(ctx, orders), int64(total), nil
}

// attachUserInfo batch-fetches the Users referenced by a page of orders and
// merges their nickname/avatar/status in, replacing the raw-SQL LEFT JOIN
// the old GORM version used (RechargeOrder has no ent edge to User).
func (s *RechargeService) attachUserInfo(ctx context.Context, orders []*ent.RechargeOrder) []models.RechargeOrderWithUser {
	userIDs := make([]string, 0, len(orders))
	seen := make(map[string]bool, len(orders))
	for _, o := range orders {
		if !seen[o.UserID] {
			seen[o.UserID] = true
			userIDs = append(userIDs, o.UserID)
		}
	}

	users, _ := database.DB.User.Query().Where(user.IDIn(userIDs...)).All(ctx)
	byID := make(map[string]*ent.User, len(users))
	for _, u := range users {
		byID[u.ID] = u
	}

	result := make([]models.RechargeOrderWithUser, len(orders))
	for i, o := range orders {
		result[i] = models.RechargeOrderWithUser{RechargeOrder: o}
		if u, ok := byID[o.UserID]; ok {
			result[i].UserNickname = u.Nickname
			result[i].UserAvatarURL = u.AvatarURL
			result[i].UserStatus = u.Status
		}
	}
	return result
}

// GetOrderByID 根据ID获取订单
func (s *RechargeService) GetOrderByID(id string) (*models.RechargeOrderWithUser, error) {
	ctx := context.Background()
	order, err := database.DB.RechargeOrder.Query().
		Where(rechargeorder.Or(rechargeorder.ID(id), rechargeorder.OrderNo(id))).
		Only(ctx)
	if err != nil {
		return nil, err
	}

	result := s.attachUserInfo(ctx, []*ent.RechargeOrder{order})
	return &result[0], nil
}

// PushBalanceUpdateToActiveDevices pushes balance_correction to all devices with active sessions for a user
func (s *RechargeService) PushBalanceUpdateToActiveDevices(userID string) {
	deviceStateService := GetDeviceStateService()
	devices := deviceStateService.GetDevicesByUser(userID)

	// Get user's current balance
	u, err := database.DB.User.Get(context.Background(), userID)
	if err != nil {
		log.Printf("Failed to get user balance for push: %v", err)
		return
	}

	// Count total active devices for this user (for other_session_count)
	totalActive := 0
	for _, device := range devices {
		if device.ActiveSessionID != "" {
			totalActive++
		}
	}

	sessionService := NewSessionService()

	for _, device := range devices {
		if device.ActiveSessionID == "" {
			continue
		}

		// Fetch actual session data for accurate balance info
		reconnData, err := sessionService.GetSessionReconnectData(device.ActiveSessionID)
		if err != nil {
			// Fallback: send basic balance with recharge flag
			var fallbackTenantMinutes int
			if device.TenantID != "" {
				tenantBalanceService := NewTenantBalanceService()
				tb, tbErr := tenantBalanceService.GetBalance(userID, device.TenantID)
				if tbErr == nil {
					fallbackTenantMinutes = tb
				}
			}
			deviceStateService.SendMessage(device.HostID, device.MachineCode, "device_state_change", map[string]interface{}{
				"event":                  "balance_correction",
				"state":                  "logged_in",
				"balance_cents":          u.BalanceCents + u.BonusBalanceCents,
				"tenant_balance_minutes": fallbackTenantMinutes,
				"global_balance_cents":   u.BalanceCents + u.BonusBalanceCents,
				"other_session_count":    totalActive - 1,
				"server_ts":              time.Now().Unix(),
			})
			continue
		}

		// Convert plan_unit to plan_unit_seconds
		var planUnitSeconds int
		if reconnData.PlanUnit == "hour" {
			planUnitSeconds = 3600
		} else if reconnData.PlanUnit == "minute" {
			planUnitSeconds = 60
		} else {
			planUnitSeconds = 60
		}

		deviceStateService.SendMessage(device.HostID, device.MachineCode, "device_state_change", map[string]interface{}{
			"event":                  "balance_correction",
			"state":                  "logged_in",
			"balance_cents":          reconnData.BalanceCents,
			"remaining_seconds":      reconnData.RemainingSeconds,
			"balance_source":         reconnData.BalanceSource,
			"plan_rate_cents":        reconnData.PlanRateCents,
			"plan_unit":              reconnData.PlanUnit,
			"plan_unit_seconds":      planUnitSeconds,
			"tenant_balance_minutes": reconnData.TenantBalanceMinutes,
			"global_balance_cents":   reconnData.GlobalBalanceCents,
			"other_session_count":    reconnData.OtherSessionCount,
			"server_ts":              time.Now().Unix(),
		})

		// Reschedule the server-side one-shot expiry timer against the
		// post-recharge remaining time now, instead of leaving the stale
		// pre-recharge timer armed until the next ~60s billing tick catches
		// up -- otherwise a session can still get force-ended right after
		// the user paid to extend it.
		sessionService.scheduleSessionExpiryForDevice(device.HostID, device.MachineCode, device.ActiveSessionID, userID, reconnData.RemainingSeconds)
	}
}
