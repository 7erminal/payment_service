package functions

import (
	"context"
	"payment_service/helpers"
	"payment_service/logging"
	"payment_service/models"
	"payment_service/structs/requests"
	"payment_service/structs/responses"

	beego "github.com/beego/beego/v2/server/web"
)

func PaymentRequestViaMobileMoney(ctx context.Context, c *beego.Controller, req requests.MomoPaymentApiRequestDTO) (responses.HubtelPaymentRequestResponseDTO, error) {
	//do something

	momoRequest := requests.HubtelMomoPaymentRequestDTO{
		CustomerName:       req.CustomerName,
		CustomerMsisdn:     req.CustomerMsisdn,
		CustomerEmail:      req.CustomerEmail,
		Channel:            req.Channel,
		Amount:             float32(req.Amount),
		PrimaryCallbackUrl: req.PrimaryCallbackUrl,
		Description:        "Payment for " + req.CustomerName,
		ClientReference:    req.ClientReference,
		Network:            req.Channel,
		ClientId:           req.ClientId,
		AuthKey:            req.AuthKey,
	}

	responseCode := false
	responseMessage := "Error processing request"
	result := responses.HubtelPaymentRequestApiResponseData{}
	resp := responses.HubtelPaymentRequestResponseDTO{
		Success:    responseCode,
		StatusDesc: responseMessage,
		Result:     &result,
	}

	requestPaymentResp, err := HubtelRequestViaMobileMoney(ctx, c, momoRequest)

	if err != nil {
		logging.For(ctx).Error("Error making payment request via mobile money", "payment_id", req.Payment.PaymentId, "error", err)
		return responses.HubtelPaymentRequestResponseDTO{
			Success:    false,
			StatusDesc: "Error processing request",
			Result:     nil,
		}, err
	}

	if requestPaymentResp.ResponseCode == "0001" {
		if status, err := models.GetStatusByNameWithContext(ctx, "PENDING"); err == nil {
			req.Payment.Status = status

			dbCtx, cancel := helpers.WriteDBCtx(ctx)
			defer cancel()
			if err := models.UpdatePaymentsByIdWithContext(dbCtx, &req.Payment); err == nil {
				logging.For(ctx).Info("Payment status updated to PENDING", "payment_id", req.Payment.PaymentId)
				responseCode = true
				responseMessage = "Payment request initiated successfully"
			} else {
				logging.For(ctx).Error("Error updating payment status to PENDING", "payment_id", req.Payment.PaymentId, "error", err)
				responseCode = false
				responseMessage = "Error updating payment status"
			}
		}
	}

	resp = responses.HubtelPaymentRequestResponseDTO{
		Success:    responseCode,
		StatusDesc: responseMessage,
		Result:     &result,
	}
	return resp, nil
}

func PaymentSendViaMobileMoney(ctx context.Context, c *beego.Controller, req requests.MomoPaymentApiRequestDTO) (responses.HubtelSendPaymentResponseDTO, error) {
	//do something

	momoRequest := requests.HubtelMomoPaymentRequestDTO{
		CustomerName:       req.CustomerName,
		CustomerMsisdn:     req.CustomerMsisdn,
		CustomerEmail:      req.CustomerEmail,
		Channel:            req.Channel,
		Amount:             float32(req.Amount),
		PrimaryCallbackUrl: req.PrimaryCallbackUrl,
		Description:        "Payment for " + req.CustomerName,
		ClientReference:    req.ClientReference,
		Network:            req.Channel,
		ClientId:           req.ClientId,
		AuthKey:            req.AuthKey,
	}

	responseCode := false
	responseMessage := "Error processing request"
	result := responses.HubtelSendPaymentApiResponseData{}
	resp := responses.HubtelSendPaymentResponseDTO{
		Success:    responseCode,
		StatusDesc: responseMessage,
		Result:     &result,
	}

	requestPaymentResp, err := HubtelSendMoneyViaMobileMoney(ctx, c, momoRequest)

	if err != nil {
		logging.For(ctx).Error("Error making send-money request via mobile money", "payment_id", req.Payment.PaymentId, "error", err)
		return responses.HubtelSendPaymentResponseDTO{
			Success:    false,
			StatusDesc: "Error processing request",
			Result:     nil,
		}, err
	}

	if requestPaymentResp.ResponseCode == "0001" {
		if status, err := models.GetStatusByNameWithContext(ctx, "PENDING"); err == nil {
			req.Payment.Status = status
			req.Payment.Charge = requestPaymentResp.Data.Charges

			dbCtx, cancel := helpers.WriteDBCtx(ctx)
			defer cancel()
			if err := models.UpdatePaymentsByIdWithContext(dbCtx, &req.Payment); err == nil {
				logging.For(ctx).Info("Payment status updated to PENDING", "payment_id", req.Payment.PaymentId)
				responseCode = true
				responseMessage = "Payment request initiated successfully"
			} else {
				logging.For(ctx).Error("Error updating payment status to PENDING", "payment_id", req.Payment.PaymentId, "error", err)
				responseCode = false
				responseMessage = "Error updating payment status"
			}
		}
	}

	resp = responses.HubtelSendPaymentResponseDTO{
		Success:    responseCode,
		StatusDesc: responseMessage,
		Result:     &result,
	}
	return resp, nil
}

func NameInquiryViaMobileMoney(ctx context.Context, c *beego.Controller, req requests.HubtelNameInquiryRequestDTO) (responses.HubtelNameInquiryResponseDTO, error) {
	//do something

	responseCode := false
	responseMessage := "Error processing request"
	result := responses.HubtelNameInquiryResponseData{}
	resp := responses.HubtelNameInquiryResponseDTO{
		Success:    responseCode,
		StatusDesc: responseMessage,
		Result:     &result,
	}

	requestNameInquiryResp, err := HubtelNameInquiry(ctx, c, req.CustomerMsisdn, req.Channel)

	if err != nil {
		logging.For(ctx).Error("Error making name inquiry via mobile money", "error", err)
		return responses.HubtelNameInquiryResponseDTO{
			Success:    false,
			StatusDesc: "Error processing request",
			Result:     nil,
		}, err
	}

	if requestNameInquiryResp.ResponseCode == "0000" {
		responseCode = true
		responseMessage = "Name inquiry successful"
		result = responses.HubtelNameInquiryResponseData{
			IsRegistered: requestNameInquiryResp.Data.IsRegistered,
			Name:         requestNameInquiryResp.Data.Name,
			Status:       requestNameInquiryResp.Data.Status,
			Profile:      requestNameInquiryResp.Data.Profile,
		}
	}

	resp = responses.HubtelNameInquiryResponseDTO{
		Success:    responseCode,
		StatusDesc: responseMessage,
		Result:     &result,
	}
	return resp, nil
}
