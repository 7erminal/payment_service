package controllers

import (
	"encoding/json"
	"errors"
	"payment_service/controllers/functions"
	"payment_service/helpers"
	"payment_service/logging"
	"payment_service/middleware"
	"payment_service/models"
	tomodels "payment_service/models/toModels"
	"payment_service/structs/requests"
	"payment_service/structs/responses"
	"strconv"
	"strings"
	"time"

	beego "github.com/beego/beego/v2/server/web"
)

// CallbackController operations for Callback
type CallbackController struct {
	beego.Controller
}

// URLMapping ...
func (c *CallbackController) URLMapping() {
	c.Mapping("Post", c.Post)
}

// Post ...
// @Title Create
// @Description create Callback
// @Param	body		body 	requests.CallbackRequest	true		"body for Callback content"
// @Success 201 {object} responses.CallbackResponse
// @Failure 403 body is empty
// @router /process [post]
func (c *CallbackController) Post() {
	var v requests.CallbackRequest
	// Callback payloads are never logged (decision on callbacks). The
	// middleware generated request/trace IDs for this provider call since
	// callbacks arrive without tracing headers; supplied header values are
	// treated as untrusted and sanitised there.
	ctx := c.Ctx.Request.Context()
	middleware.SetBusinessCode(ctx, "CALLBACK_PROCESS")
	if err := json.Unmarshal(c.Ctx.Input.RequestBody, &v); err != nil {
		c.Data["json"] = map[string]string{"error": "Invalid request body"}
		c.Ctx.Output.SetStatus(400)
		c.ServeJSON()
		return
	}

	responseCode := 606
	responseMessage := "Invalid request"

	// Handle successful callback
	// transactionId := ""
	// if v.ClientReference != nil {
	// 	logs.Info("Transaction ID found in request: ", *v.ClientReference)
	// 	transactionId = *v.ClientReference
	// }
	// logs.Info("About to get transaction by ID: ", transactionId)
	// id, err := strconv.ParseInt(transactionId, 10, 64)
	// if err != nil {
	// 	logs.Error("Invalid transaction ID: %v", err)
	// 	responseCode = false
	// 	responseMessage = "Invalid transaction ID"
	// 	resp := responses.CallbackResponse{
	// 		StatusCode:    responseCode,
	// 		StatusMessage: responseMessage,
	// 		Result:        nil,
	// 	}
	// 	c.Data["json"] = resp
	// 	c.Ctx.Output.SetStatus(400)
	// 	c.ServeJSON()
	// 	return
	// }
	txnCtx, txnCancel := helpers.ReadDBCtx(ctx)
	defer txnCancel()
	if resp, err := models.GetPaymentsByTxnReferenceWithContext(txnCtx, *v.TransactionId); err == nil {
		logging.For(ctx).Info("Callback received for payment", "payment_id", resp.PaymentId, "provider_reference", *v.TransactionId)
		if resp != nil {
			// Update the transaction status
			statusCode := v.Status
			logging.For(ctx).Info("Updating payment status", "payment_id", resp.PaymentId, "status", statusCode)

			stCtx, stCancel := helpers.ReadDBCtx(ctx)
			defer stCancel()
			status, err := models.GetStatusByNameWithContext(stCtx, statusCode)
			if err == nil {
				resp.Status = status
				resp.DateModified = time.Now()
				if v.ExternalTransactionId != nil {
					resp.ReferenceNumber = *v.ExternalTransactionId
				}
				resp.DateProcessed = time.Now()
				resp.Charge = v.Charges
				// resp.OtherCharge = v.AmountCharged
				resp.PaymentAmount = v.AmountCharged
				resp.Commission, _ = strconv.ParseFloat(v.Commission, 64)
			} else {
				middleware.SetOutcome(ctx, "callback_status_not_found")
				c.Data["json"] = map[string]string{"error": "Status code not found"}
				c.Ctx.Output.SetStatus(404)
			}

			wctx, wcancel := helpers.WriteDBCtx(ctx)
			defer wcancel()
			if err := models.UpdatePaymentsByIdWithContext(wctx, resp); err != nil {
				logging.For(ctx).Error("Failed to update payment status", "payment_id", resp.PaymentId, "error", err)
				responseCode = 607
				responseMessage = "Failed to update transaction status"
				resp := responses.CallbackResponse{
					StatusCode:    responseCode,
					StatusMessage: responseMessage,
					Result:        nil,
				}
				c.Data["json"] = resp
				c.Ctx.Output.SetStatus(200)
			} else {
				middleware.SetOutcome(ctx, "callback_updated")
				// c.Data["json"] = map[string]string{"message": "Transaction updated successfully"}

				// Update payment history
				var fields []string
				var sortby []string
				var order []string
				var query = make(map[string]string)
				var limit int64 = 10
				var offset int64

				querySearch := "Payment__PaymentId:" + strconv.FormatInt(resp.PaymentId, 10)
				// query: k:v,k:v
				if v := querySearch; v != "" {
					for _, cond := range strings.Split(v, ",") {
						kv := strings.SplitN(cond, ":", 2)
						if len(kv) != 2 {
							c.Data["json"] = errors.New("Error: invalid query key/value pair")
							c.ServeJSON()
							return
						}
						k, v := kv[0], kv[1]
						query[k] = v
					}
				}

				var paymentHistoryResponses []responses.PaymentHistoryResponse

				phCtx, phCancel := helpers.ReadDBCtx(ctx)
				defer phCancel()
				paymentHist, err := models.GetAllPayment_historyWithContext(phCtx, query, fields, sortby, order, offset, limit)
				if err == nil {
					for _, v := range paymentHist {
						paymentHistObj := v.(models.Payment_history)

						paymentHistObj.Status = status.StatusId
						paymentHistObj.DateModified = time.Now()

						if err := models.UpdatePayment_historyByIdWithCtx(wctx, &paymentHistObj); err != nil {
							logging.For(ctx).Error("Failed to update payment history", "payment_id", resp.PaymentId, "error", err)
						} else {
							logging.For(ctx).Info("Payment history updated successfully", "payment_id", resp.PaymentId, "payment_history_id", paymentHistObj.PaymentHistoryId)
						}

						paymentHistoryResponse := responses.PaymentHistoryResponse{
							PaymentHistoryId: paymentHistObj.PaymentHistoryId,
							PaymentId:        paymentHistObj.Payment.PaymentId,
							Status:           status.Status,
							Service:          paymentHistObj.Service,
							Narration:        paymentHistObj.Narration,
							Reference:        paymentHistObj.Reference,
							DateCreated:      paymentHistObj.DateCreated,
							DateModified:     paymentHistObj.DateModified,
							CreatedBy:        paymentHistObj.CreatedBy,
							ModifiedBy:       paymentHistObj.ModifiedBy,
							Active:           paymentHistObj.Active,
						}
						paymentHistoryResponses = append(paymentHistoryResponses, paymentHistoryResponse)
					}

				} else {
					logging.For(ctx).Error("Failed to retrieve payment history", "payment_id", resp.PaymentId, "error", err)
				}

				// Update request with callback data. The marshalled callback
				// payload is stored in the DB but never logged.
				resText, err := json.Marshal(v)
				if err != nil {
					logging.For(ctx).Error("Failed to marshal callback request", "error", err)
				}

				rqCtx, rqCancel := helpers.ReadDBCtx(ctx)
				defer rqCancel()
				logging.For(ctx).Info("Updating request record with callback outcome", "request_id_record", resp.Request.RequestId)
				if request, err := models.GetRequestByIdWithContext(rqCtx, resp.Request.RequestId); err == nil {
					request.CallbackResponse = string(resText)

					request.DateModified = time.Now()
					if err := models.UpdateRequestByIdWithCtx(wctx, request); err != nil {
						logging.For(ctx).Error("Failed to update request", "request_id_record", resp.Request.RequestId, "error", err)
					} else {
						logging.For(ctx).Info("Request updated successfully with callback outcome", "request_id_record", resp.Request.RequestId)
					}
				} else {
					logging.For(ctx).Error("Failed to retrieve request by ID", "request_id_record", resp.Request.RequestId, "error", err)
				}

				logging.For(ctx).Info("Callback processed", "payment_id", resp.PaymentId, "transaction_id", resp.TransactionId)

				var sender models.Customers
				getCustReq := requests.GetCustomerRequest{CustomerId: resp.Sender}
				if s, err := functions.GetCustomer(ctx, &c.Controller, getCustReq); err == nil {
					if s.StatusCode == 200 && s.Customer != nil {
						sender = tomodels.CustomerResponseToModel(s.Customer)
					}
				} else {
					logging.For(ctx).Error("Error getting customer", "error", err.Error())
				}

				var receiver models.Users
				if u, err := functions.GetUser(ctx, &c.Controller, requests.GetUserRequest{UserId: resp.Reciever}); err == nil {
					if u.StatusCode == 200 && u.User != nil {
						receiver = tomodels.UserResponseToModel(u.User)
						logging.For(ctx).Info("User found and initialized", "receiver_id", resp.Reciever)
					}
				} else {
					logging.For(ctx).Error("Error getting user", "receiver_id", resp.Reciever, "error", err.Error())
				}

				responseCode = 200
				responseMessage = "Transaction updated successfully"
				payment := responses.PaymentResponse{
					TransactionId:   resp.TransactionId,
					Sender:          sender.FullName,
					Reciever:        receiver.FullName,
					Amount:          resp.Amount,
					Commission:      resp.Commission,
					Charge:          resp.Charge,
					OtherCharge:     resp.OtherCharge,
					PaymentAmount:   resp.PaymentAmount,
					PaymentMethod:   resp.PaymentMethod,
					PaymentProof:    resp.PaymentProof,
					Status:          resp.Status,
					Service:         resp.Service,
					SenderAccount:   resp.SenderAccount,
					ReceiverAccount: resp.ReceiverAccount,
					ReferenceNumber: resp.ReferenceNumber,
					ServiceNetwork:  resp.ServiceNetwork,
					ServicePackage:  resp.ServicePackage,
					DateCreated:     resp.DateCreated,
					DateModified:    resp.DateModified,
					ProcessedDate:   resp.DateProcessed,
					Active:          resp.Active,
					PaymentHistory:  &paymentHistoryResponses,
				}
				resp := responses.CallbackResponse{
					StatusCode:    responseCode,
					StatusMessage: responseMessage,
					Result:        &payment,
				}
				c.Data["json"] = resp
				c.Ctx.Output.SetStatus(200)
			}
		} else {
			logging.For(ctx).Warn("Transaction not found for provider reference", "provider_reference", *v.TransactionId)
			middleware.SetOutcome(ctx, "transaction_not_found")
			responseCode = 608
			responseMessage = "Transaction not found"
			resp := responses.CallbackResponse{
				StatusCode:    responseCode,
				StatusMessage: responseMessage,
				Result:        nil,
			}
			c.Data["json"] = resp
			// c.Data["json"] = map[string]string{"error": "Transaction not found"}
			c.Ctx.Output.SetStatus(200)
		}
	} else {
		c.Data["json"] = map[string]string{"error": "Failed to retrieve transaction"}
		logging.For(ctx).Error("Failed to retrieve transaction", "error", err.Error())
		middleware.SetOutcome(ctx, "transaction_retrieval_failed")
		responseCode = 609
		responseMessage = "Failed to retrieve transaction"
		resp := responses.CallbackResponse{
			StatusCode:    responseCode,
			StatusMessage: responseMessage,
			Result:        nil,
		}
		c.Data["json"] = resp
		// c.Data["json"] = map[string]string{"error": "Transaction not found"}
		c.Ctx.Output.SetStatus(200)
	}

	c.ServeJSON()
}
