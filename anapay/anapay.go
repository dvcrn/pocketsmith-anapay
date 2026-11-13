package anapay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// baseURL is the ANA Pay (nanpy) REST API on the shared mkpst prepaid platform.
const baseURL = "https://teikei1.api.mkpst.com"

type Client struct{}

func NewClient() *Client {
	return &Client{}
}

// LoginResponse represents the response from the login endpoint
type LoginResponse struct {
	EmailAuthenticated string `json:"emailAuthenticated"`
	LoginAuthID        string `json:"loginAuthId"`
	AccessToken        string `json:"accessToken"`
	TokenType          string `json:"tokenType"`
	ExpiresIn          string `json:"expiresIn"`
	RefreshToken       string `json:"refreshToken"`
	Scope              string `json:"scope"`
}

// AccountInfo represents the account information
type CreditCardInfo struct {
	PaymentSourceID        string      `json:"paymentSourceId"`
	Digit4byte             string      `json:"digit4byte"`
	Brand                  string      `json:"brand"`
	ChargeAvailability     string      `json:"chargeAvailability"`
	PaymentAvailability    string      `json:"paymentAvailability"`
	SpecificCreditCardType interface{} `json:"specificCreditCardType"`
}

type PointInfo struct {
	PointNumber           string `json:"pointNumber"`
	PointPriorityUseSetup string `json:"pointPriorityUseSetup"`
}

type NFCRegisterStatus struct {
	ApplePayIDRegisterStatus         string `json:"applePayIdRegisterStatus"`
	ApplePayVisaTouchRegisterStatus  string `json:"applePayVisaTouchRegisterStatus"`
	GooglePayIDRegisterStatus        string `json:"googlePayIdRegisterStatus"`
	GooglePayVisaTouchRegisterStatus string `json:"googlePayVisaTouchRegisterStatus"`
}

type ServiceRegisterStatus struct {
	HousePrepaid   string `json:"housePrepaid"`
	BrandPrepaid   string `json:"brandPrepaid"`
	CrankUp        string `json:"crankUp"`
	LinkSettlement string `json:"linkSettlement"`
	EKyc           string `json:"eKyc"`
	EKycResult     string `json:"eKycResult"`
}

type AccountInfo struct {
	AllianceID            string                `json:"allianceId"`
	ReferenceNumber       string                `json:"referenceNumber"`
	AccountStatus         string                `json:"accountStatus"`
	Balance               string                `json:"balance"`
	MainPaymentSourceID   string                `json:"mainPaymentSourceId"`
	CreditCardInfo        []CreditCardInfo      `json:"creditCardInfo"`
	BankPayInfo           []interface{}         `json:"bankPayInfo"`
	PointInfo             PointInfo             `json:"pointInfo"`
	NFCRegisterStatus     NFCRegisterStatus     `json:"nfcRegisterStatus"`
	ServiceRegisterStatus ServiceRegisterStatus `json:"serviceRegisterStatus"`
	BankpayFirstAuthFlag  string                `json:"bankpayFirstAuthFlag"`
}

// Transaction represents a single transaction
// example:
//
//	 {
//	  "saleDatetime": "20241223011207",
//	  "settlementType": "",
//	  "dealType": "05",
//	  "delKbn": "01",
//	  "descriptionType": "3009",
//	  "shopName": "",
//	  "amount": "5000",
//	  "walletSettlementNo": "23123401120741221241",
//	  "walletSettlementSubNo": "01",
//	  "pointConversionAmount": ""
//	}
type Transaction struct {
	SaleDatetime          string `json:"saleDatetime"`
	SettlementType        string `json:"settlementType"`
	DealType              string `json:"dealType"`
	DelKbn                string `json:"delKbn"`
	DescriptionType       string `json:"descriptionType"`
	ShopName              string `json:"shopName"`
	Amount                string `json:"amount"`
	WalletSettlementNo    string `json:"walletSettlementNo"`
	WalletSettlementSubNo string `json:"walletSettlementSubNo"`
	PointConversionAmount string `json:"pointConversionAmount"`
}

// TransactionResponse represents the response from the transactions endpoint
type TransactionResponse struct {
	History []Transaction `json:"history"`
}

// requestHeaders mirror what the ANA Mileage 4.71.0 iOS app sends to the wallet
// API. Accept-Encoding: gzip is added by net/http, which also decompresses.
func requestHeaders(accessToken string) map[string]string {
	h := map[string]string{
		"Accept":          "application/json",
		"Content-Type":    "application/json",
		"Connection":      "keep-alive",
		"User-Agent":      "ANAMileage/4.71.0 (iOS 27.2.0)",
		"Accept-Language": "en-JP;q=1.0, ja-JP;q=0.9",
	}
	if accessToken != "" {
		h["Authorization"] = "Bearer " + accessToken
	}
	return h
}

// doJSON performs a JSON request against the wallet API. An empty accessToken
// sends no Authorization header. If out is non-nil the response body is decoded
// into it; pass nil for endpoints that return no body.
func doJSON(method, url, accessToken string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("error marshaling request body: %w", err)
		}
		reader = bytes.NewReader(jsonBody)
	}

	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		return fmt.Errorf("error creating request: %w", err)
	}
	for key, value := range requestHeaders(accessToken) {
		req.Header.Set(key, value)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("error making request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("error reading response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("unexpected status %d from %s %s: %s", resp.StatusCode, method, url, string(respBody))
	}

	if out != nil {
		if err := json.Unmarshal(respBody, out); err != nil {
			return fmt.Errorf("error unmarshaling response: %w", err)
		}
	}
	return nil
}

// PINRequiredError is returned by Login when the wallet session was last held by
// another device. The server has sent an SMS code, and the limited-scope
// (w_account_auth) token in Login must be upgraded via ConfirmLoginPIN before
// any read endpoint will accept it.
type PINRequiredError struct {
	Login *LoginResponse
}

func (e *PINRequiredError) Error() string {
	return "ANA Pay login requires the SMS code sent to the registered phone (session was taken over by another device)"
}

// Login authenticates the wallet with its anaWalletId and the deviceId it is
// bound to. Returns *PINRequiredError (check with errors.As) when the server
// demands SMS verification.
//
// POST /ana/accounts/login
func Login(anaWalletID, deviceID string) (*LoginResponse, error) {
	body := map[string]string{
		"anaWalletId": anaWalletID,
		"deviceId":    deviceID,
	}
	var out LoginResponse
	if err := doJSON("POST", baseURL+"/ana/accounts/login", "", body, &out); err != nil {
		return nil, err
	}
	if out.LoginAuthID != "" {
		return nil, &PINRequiredError{Login: &out}
	}
	return &out, nil
}

// ConfirmLoginPIN exchanges the SMS code for a full-scope token, using the
// loginAuthId and limited access token from a PIN-gated Login.
//
// POST /accounts/login/pin
func ConfirmLoginPIN(pending *LoginResponse, authCode string) (*LoginResponse, error) {
	body := map[string]string{
		"authCode":    authCode,
		"loginAuthId": pending.LoginAuthID,
	}
	var out LoginResponse
	if err := doJSON("POST", baseURL+"/accounts/login/pin", pending.AccessToken, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetAccounts retrieves account information, including the wallet balance.
//
// GET /accounts
func GetAccounts(accessToken string) (*AccountInfo, error) {
	var out AccountInfo
	if err := doJSON("GET", baseURL+"/accounts?balanceReferenceFlag=1&nfcStatusReferenceFlag=1", accessToken, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetTransactions retrieves one page of transaction history.
//
// GET /salesDetails
func GetTransactions(accessToken string, pageNumber, pageSize int) ([]Transaction, error) {
	if pageNumber == 0 {
		pageNumber = 1
	}
	if pageSize == 0 {
		pageSize = 999
	}

	url := fmt.Sprintf("%s/salesDetails?pageSize=%d&pageNumber=%d&historyType=&settlementType=", baseURL, pageSize, pageNumber)
	var out TransactionResponse
	if err := doJSON("GET", url, accessToken, nil, &out); err != nil {
		return nil, err
	}
	return out.History, nil
}
