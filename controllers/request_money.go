package controllers

import (
	"encoding/json"
	"payment_service/controllers/functions"
	"payment_service/helpers"
	"payment_service/logging"
	"payment_service/middleware"
	"payment_service/models"
	"payment_service/structs/requests"
	"payment_service/structs/responses"
	"strconv"
	"time"

	beego "github.com/beego/beego/v2/server/web"
)

// Request_moneyController operations for Request_money
type Request_moneyController struct {
	beego.Controller
}

// URLMapping ...
func (c *Request_moneyController) URLMapping() {
	c.Mapping("RequestMoneyViaMomo", c.RequestMoneyViaMomo)
}

// RequestMoneyViaMomo ...
// @Title RequestMoneyViaMomo
// @Description create Request_money
// @Param	body		body 	requests.MomoPaymentRequestDTO	true		"body for Request_money content"
// @Success 201 {object} models.Request_money
// @Failure 403 body is empty
// @router /momo/ [post]
func (c *Request_moneyController) RequestMoneyViaMomo() {
	var v requests.MomoPaymentRequestDTO
	json.Unmarshal(c.Ctx.Input.RequestBody, &v)
	ctx := c.Ctx.Request.Context()
	middleware.SetBusinessCode(ctx, "REQUEST_MONEY")
	responseCode := 401
	responseMessage := "Error processing request"
	resp := responses.RequestMoneyResponseDTO{
		StatusCode: responseCode,
		Result:     nil,
		StatusDesc: responseMessage,
	}
	paymentId := v.PaymentId
	logging.For(ctx).Info("Processing request-money", "payment_id", paymentId, "reference", v.ClientReference)

	id, perr := strconv.ParseInt(paymentId, 10, 64)
	if perr != nil {
		logging.For(ctx).Error("Invalid payment ID", "payment_id", paymentId, "error", perr)
		middleware.SetOutcome(ctx, "invalid_payment_id")
		resp = responses.RequestMoneyResponseDTO{StatusCode: 400, Result: nil, StatusDesc: "Invalid payment ID: " + perr.Error()}
		c.Data["json"] = resp
		c.ServeJSON()
		return
	}

	clientId, _ := strconv.ParseInt(v.ClientId, 10, 64)
	ciCtx, ciCancel := helpers.ReadDBCtx(ctx)
	defer ciCancel()
	if corpInfo, err := models.GetCorporateinfoByIdWithContext(ciCtx, clientId); err == nil {
		pCtx, pCancel := helpers.ReadDBCtx(ctx)
		defer pCancel()
		if payment, err := models.GetPaymentsByIdWithContext(pCtx, id); err == nil {
			logging.For(ctx).Info("Payment found", "payment_id", payment.PaymentId, "transaction_id", payment.TransactionId)
			nCtx, nCancel := helpers.ReadDBCtx(ctx)
			defer nCancel()
			if network, err := models.GetNetworksByCodeWithContext(nCtx, v.Channel); err == nil {
				if v.Operator == "HUBTEL" {
					customerName := v.CustomerName
					callbackurl := v.PrimaryCallbackUrl
					if callbackurl == "" {
						apCtx, apCancel := helpers.ReadDBCtx(ctx)
						defer apCancel()
						if cbr, err := models.GetApplication_propertyByCodeWithContext(apCtx, "HUBTEL_PAYMENT_CALLBACK_URL"); err == nil {
							callbackurl = cbr.PropertyValue
						} else {
							logging.For(ctx).Error("Failed to get callback URL", "error", err)
						}
					}

					stCtx, stCancel := helpers.ReadDBCtx(ctx)
					defer stCancel()
					if status, err := models.GetStatusByNameWithContext(stCtx, "PENDING"); err == nil {
						var payment_history models.Payment_history = models.Payment_history{
							Payment:      payment,
							Status:       status.StatusId,
							Service:      "MOBILEMONEY",
							Narration:    "Requesting money via Mobile Money for Payment ID " + paymentId,
							Reference:    v.Channel,
							DateCreated:  time.Now(),
							DateModified: time.Now(),
							CreatedBy:    "1",
							ModifiedBy:   "1",
							Active:       1,
						}
						wctx, wcancel := helpers.WriteDBCtx(ctx)
						defer wcancel()
						if _, err := models.AddPayment_historyWithCtx(wctx, &payment_history); err == nil {
							authkey := helpers.ConvertToBase64(corpInfo.ApiId + ":" + corpInfo.ApiKey)
							momoRequest := requests.MomoPaymentApiRequestDTO{
								Payment:            *payment,
								CustomerName:       customerName,
								CustomerMsisdn:     v.CustomerMsisdn,
								CustomerEmail:      v.CustomerEmail,
								Channel:            network.NetworkReferenceId,
								Amount:             float32(v.Amount),
								PrimaryCallbackUrl: callbackurl,
								Description:        "Payment for " + customerName,
								ClientReference:    v.ClientReference,
								ClientId:           corpInfo.DepositId,
								AuthKey:            authkey,
							}

							paymentResp := responses.RequestMoneyDataResponse{
								PaymentId:          v.PaymentId,
								Amount:             payment.Amount,
								SenderAccount:      payment.SenderAccount,
								ReceiverAccount:    payment.ReceiverAccount,
								ReferenceNumber:    payment.ReferenceNumber,
								Description:        payment.Narration,
								AmountAfterCharges: payment.OtherCharge,
								AmountCharged:      payment.Charge,
								PaymentDate:        payment.DateCreated.Format("2006-01-02 15:04:05"),
							}

							if hubtelResp, err := functions.PaymentRequestViaMobileMoney(ctx, &c.Controller, momoRequest); err == nil {
								logging.For(ctx).Info("Hubtel payment request response received", "reference", v.ClientReference)
								if hubtelResp.Success {
									responseCode = 200
									responseMessage = "Payment request successful"
									middleware.SetOutcome(ctx, "request_money_success")

									payment.ReferenceNumber = hubtelResp.Result.ClientReference
									paymentResp.Description = hubtelResp.Result.Description
									paymentResp.AmountAfterCharges = hubtelResp.Result.AmountAfterCharges
									paymentResp.AmountCharged = hubtelResp.Result.AmountCharged
									paymentResp.PaymentDate = hubtelResp.Result.PaymentDate
									resp = responses.RequestMoneyResponseDTO{StatusCode: responseCode, Result: &paymentResp, StatusDesc: responseMessage}
								} else {
									responseMessage = "Payment request failed! " + hubtelResp.StatusDesc
									middleware.SetOutcome(ctx, "request_money_declined")
									resp = responses.RequestMoneyResponseDTO{StatusCode: responseCode, Result: &paymentResp, StatusDesc: responseMessage}
								}
							}

						} else {
							logging.For(ctx).Error("Failed to create payment history record", "error", err)
							middleware.SetOutcome(ctx, "request_money_history_failed")
							resp = responses.RequestMoneyResponseDTO{StatusCode: 807, Result: nil, StatusDesc: "Order error! " + err.Error()}
						}
					} else {
						logging.For(ctx).Error("Unable to get status PENDING", "error", err)
						middleware.SetOutcome(ctx, "status_not_found")
						resp = responses.RequestMoneyResponseDTO{StatusCode: 808, Result: nil, StatusDesc: "Order error! " + err.Error()}
					}
				}

			} else {
				logging.For(ctx).Error("Unable to get network", "error", err.Error())
				middleware.SetOutcome(ctx, "network_not_found")
				resp = responses.RequestMoneyResponseDTO{StatusCode: 806, Result: nil, StatusDesc: "Order error! " + err.Error()}
			}
		} else {
			logging.For(ctx).Error("Unable to find payment", "payment_id", paymentId, "error", err.Error())
			middleware.SetOutcome(ctx, "payment_not_found")
			resp = responses.RequestMoneyResponseDTO{StatusCode: 805, Result: nil, StatusDesc: "Order error! " + err.Error()}
		}
	} else {
		logging.For(ctx).Error("Unable to find corporate info", "error", err.Error())
		middleware.SetOutcome(ctx, "corporate_info_not_found")
		resp = responses.RequestMoneyResponseDTO{StatusCode: 804, Result: nil, StatusDesc: "Order error! " + err.Error()}
	}
	c.Data["json"] = resp
	c.ServeJSON()
}
