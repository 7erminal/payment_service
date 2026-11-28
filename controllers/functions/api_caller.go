package functions

import (
	"context"
	"encoding/json"
	"io"
	"payment_service/api"
	"payment_service/helpers"
	"payment_service/logging"
	"payment_service/structs/requests"
	"payment_service/structs/responses"

	beego "github.com/beego/beego/v2/server/web"
)

// HubtelRequestViaMobileMoney sends a "receive money" payment request to
// Hubtel. Trace IDs are forwarded ONLY when the host is on
// INTERNAL_TRACE_HOSTS (Hubtel never is). No phone numbers, amounts,
// authorization keys, request bodies or response payloads are logged —
// only the business reference.
func HubtelRequestViaMobileMoney(ctx context.Context, c *beego.Controller, req requests.HubtelMomoPaymentRequestDTO) (responses.HubtelPaymentRequestApiResponseDTO, error) {
	host, _ := beego.AppConfig.String("hubtelReceiveBaseUrl")
	salesId := req.ClientId
	authorizationKey := req.AuthKey

	logging.For(ctx).Info("Sending Hubtel receive-money payment request", "reference", req.ClientReference)

	request := api.NewRequest(
		host,
		"/"+salesId+"/receive/mobilemoney",
		api.POST)
	request.HeaderField["Authorization"] = "Basic " + authorizationKey
	request.InterfaceParams["CustomerName"] = req.CustomerName
	request.InterfaceParams["Amount"] = req.Amount
	request.InterfaceParams["PrimaryCallbackUrl"] = req.PrimaryCallbackUrl
	request.InterfaceParams["ClientReference"] = req.ClientReference
	request.InterfaceParams["CustomerMsisdn"] = req.CustomerMsisdn
	request.InterfaceParams["CustomerEmail"] = req.CustomerEmail
	request.InterfaceParams["Channel"] = req.Channel
	request.InterfaceParams["Description"] = req.Description

	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "body",
	}
	callCtx, cancel := helpers.OutboundCallCtx(ctx)
	defer cancel()
	res, err := client.SendRequestWithContext(callCtx)
	if err != nil {
		logging.For(ctx).Error("Hubtel receive-money request failed", "reference", req.ClientReference, "error", err.Error())
		c.Data["json"] = err.Error()
		return responses.HubtelPaymentRequestApiResponseDTO{}, err
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
		return responses.HubtelPaymentRequestApiResponseDTO{}, err
	}

	var data responses.HubtelPaymentRequestApiResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	logging.For(ctx).Info("Hubtel receive-money response received", "reference", req.ClientReference, "response_code", data.ResponseCode)

	return data, nil
}

// HubtelSendMoneyViaMobileMoney sends a "send money" request to Hubtel.
// See HubtelRequestViaMobileMoney for the logging/forwarding rules.
func HubtelSendMoneyViaMobileMoney(ctx context.Context, c *beego.Controller, req requests.HubtelMomoPaymentRequestDTO) (responses.HubtelSendPaymentApiResponseDTO, error) {
	host, _ := beego.AppConfig.String("hubtelSendBaseUrl")
	prepaidId := req.ClientId
	authorizationKey := req.AuthKey

	logging.For(ctx).Info("Sending Hubtel send-money request", "reference", req.ClientReference)

	request := api.NewRequest(
		host,
		"/"+prepaidId+"/send/mobilemoney",
		api.POST)
	request.HeaderField["Authorization"] = "Basic " + authorizationKey
	request.InterfaceParams["RecipientName"] = req.CustomerName
	request.InterfaceParams["Amount"] = req.Amount
	request.InterfaceParams["PrimaryCallbackUrl"] = req.PrimaryCallbackUrl
	request.InterfaceParams["ClientReference"] = req.ClientReference
	request.InterfaceParams["RecipientMsisdn"] = req.CustomerMsisdn
	request.InterfaceParams["CustomerEmail"] = req.CustomerEmail
	request.InterfaceParams["Channel"] = req.Channel
	request.InterfaceParams["Description"] = req.Description

	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "body",
	}
	callCtx, cancel := helpers.OutboundCallCtx(ctx)
	defer cancel()
	res, err := client.SendRequestWithContext(callCtx)
	if err != nil {
		logging.For(ctx).Error("Hubtel send-money request failed", "reference", req.ClientReference, "error", err.Error())
		c.Data["json"] = err.Error()
		return responses.HubtelSendPaymentApiResponseDTO{}, err
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
		return responses.HubtelSendPaymentApiResponseDTO{}, err
	}

	var data responses.HubtelSendPaymentApiResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	logging.For(ctx).Info("Hubtel send-money response received", "reference", req.ClientReference, "response_code", data.ResponseCode)

	return data, nil
}

// HubtelNameInquiry performs a Hubtel name inquiry. The msisdn is part of
// the outbound URL query string, so the URL itself is never logged; the
// api client logs the host only.
func HubtelNameInquiry(ctx context.Context, c *beego.Controller, mobileNumber string, channel string) (responses.HubtelNameInquiryApiResponseDTO, error) {
	host, _ := beego.AppConfig.String("hubtelNameInquiryBaseUrl")
	salesId, _ := beego.AppConfig.String("hubtelSalesID")
	authorizationKey, _ := beego.AppConfig.String("authorizationKeySales")

	logging.For(ctx).Info("Sending Hubtel name inquiry")

	// serviceId, _ := helpers.GetServiceId(req.Network)

	request := api.NewRequest(
		host,
		"/"+salesId+"/mobilemoney/verify?channel="+channel+"&customerMsisdn="+mobileNumber,
		api.GET)
	request.HeaderField["Authorization"] = "Basic " + authorizationKey

	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "params",
	}
	callCtx, cancel := helpers.OutboundCallCtx(ctx)
	defer cancel()
	res, err := client.SendRequestWithContext(callCtx)
	if err != nil {
		logging.For(ctx).Error("Hubtel name inquiry failed", "error", err.Error())
		c.Data["json"] = err.Error()
		return responses.HubtelNameInquiryApiResponseDTO{}, err
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
		return responses.HubtelNameInquiryApiResponseDTO{}, err
	}

	var data responses.HubtelNameInquiryApiResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	logging.For(ctx).Info("Hubtel name inquiry response received", "response_code", data.ResponseCode)

	return data, nil
}
