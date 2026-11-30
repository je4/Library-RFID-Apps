package web

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/Open-LibraryConnect/go-libraryclient/pkg/libraryclient"
	"github.com/gin-gonic/gin"
	"github.com/je4/Library-RFID-Apps/pkg/desk"
)

// LoanAFIRequestPayload defines the JSON payload for setting AFI via API.
type LoanAFIRequestPayload struct {
	AFI    string   `json:"afi"`
	Action string   `json:"action"`
	UIDs   []string `json:"uids"`
}

func (ctrl *Controller) handleAPIStatus(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"app":        "rfidex",
		"clientName": ctrl.cfg.ClientName,
		"wsbroker":   ctrl.cfg.WSBroker,
		"channels":   ctrl.cfg.Channels,
		"tagsCount":  ctrl.hub.Count(),
	})
}

func (ctrl *Controller) handleAPITags(c *gin.Context) {
	channel := c.Query("channel")
	c.JSON(http.StatusOK, ctrl.hub.GetTags(channel))
}

func (ctrl *Controller) handleClearTagsJSON(c *gin.Context) {
	channel := c.Query("channel")
	if channel != "" {
		ctrl.hub.ClearForChannel(channel)
	} else {
		ctrl.hub.Clear()
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "message": "all tags cleared"})
}

func (ctrl *Controller) handleAPILoanTags(c *gin.Context) {
	channel := c.Query("channel")
	active := ctrl.hub.GetActiveTagsForChannel(channel, "*")
	c.JSON(http.StatusOK, active)
}

func (ctrl *Controller) handleAPILoanAFI(c *gin.Context) {
	var payload LoanAFIRequestPayload
	_ = c.ShouldBindJSON(&payload)

	afi := payload.AFI
	if afi == "" {
		if strings.EqualFold(payload.Action, "secure") || strings.EqualFold(payload.Action, "sichern") {
			afi = libraryclient.AFISecured
		} else if strings.EqualFold(payload.Action, "unsecure") || strings.EqualFold(payload.Action, "entsichern") {
			afi = libraryclient.AFIUnsecured
		} else {
			afi = libraryclient.AFISecured
		}
	}

	channel := c.Query("channel")
	ctx := c.Request.Context()
	activeTags := ctrl.hub.GetActiveTagsForChannel(channel, "*")
	tagMap := make(map[string]*desk.TagItem)
	for _, t := range activeTags {
		if t.UID != "" {
			tagMap[t.UID] = t
		}
	}

	uids := payload.UIDs
	if len(uids) == 0 {
		for _, t := range activeTags {
			if t.UID != "" && !strings.EqualFold(t.AFI, afi) {
				uids = append(uids, t.UID)
			}
		}
	}

	if ctrl.logger != nil {
		ctrl.logger.Info().
			Str("afi", afi).
			Str("status", libraryclient.AFISecurityStatus(afi)).
			Int("tagsCount", len(uids)).
			Strs("uids", uids).
			Msg("AFI security update triggered via API")
	}

	if len(uids) > 0 {
		ctrl.hub.SetTagAFIPending(uids...)
	}

	var writeErrors []string
	hadSyncWrite := false
	if ctrl.rfidClient != nil {
		if len(uids) == 0 {
			req := libraryclient.NewWriteAFIRequest(afi)
			if channel != "" {
				hadSyncWrite = true
				resp, err := ctrl.rfidClient.WriteAFI(ctx, channel, req)
				if err != nil {
					writeErrors = append(writeErrors, err.Error())
				} else if resp != nil && !resp.Data.IsSuccess() {
					writeErrors = append(writeErrors, resp.Data.GetError())
				}
			}
		} else {
			// Cluster targets by daemon source and reader ID so each write request addresses the correct daemon & reader
			type readerClusterKey struct {
				target   string
				readerID string
			}
			clusterMap := make(map[readerClusterKey][]string)
			for _, uid := range uids {
				var targetDaemon string
				var readerID string
				if tag, ok := tagMap[uid]; ok {
					targetDaemon = tag.Source
					readerID = tag.ReaderID
				}
				if targetDaemon == "" {
					targetDaemon = readerID
				}
				if targetDaemon == "" {
					targetDaemon = channel
				}
				if targetDaemon == "" && len(ctrl.cfg.Channels) > 0 {
					targetDaemon = ctrl.cfg.Channels[0]
				}
				key := readerClusterKey{
					target:   targetDaemon,
					readerID: readerID,
				}
				clusterMap[key] = append(clusterMap[key], uid)
			}

			// Execute batch write per cluster
			for key, clusterUIDs := range clusterMap {
				if len(clusterUIDs) == 0 {
					continue
				}
				hadSyncWrite = true
				clusterReq := libraryclient.NewWriteAFIBatchRequest(afi, clusterUIDs)
				clusterReq.ReaderID = key.readerID

				resp, err := ctrl.rfidClient.WriteAFI(ctx, key.target, clusterReq)
				if err != nil {
					for _, uid := range clusterUIDs {
						ctrl.hub.SetTagAFIResult(uid, afi, false, err.Error())
						writeErrors = append(writeErrors, fmt.Sprintf("%s: %s", uid, err.Error()))
					}
					if ctrl.logger != nil {
						ctrl.logger.Warn().Err(err).Str("target", key.target).Str("readerId", key.readerID).Strs("uids", clusterUIDs).Msg("failed to write batch AFI update to reader via API")
					}
				} else if resp != nil {
					for _, uid := range clusterUIDs {
						if resp.Data.IsTagSuccessful(uid) {
							ctrl.hub.SetTagAFIResult(uid, afi, true, "")
						} else {
							errMsg := resp.Data.GetTagError(uid)
							if errMsg == "" {
								errMsg = "AFI-Schreibfehler"
							}
							ctrl.hub.SetTagAFIResult(uid, afi, false, errMsg)
							writeErrors = append(writeErrors, fmt.Sprintf("%s: %s", uid, errMsg))
							if ctrl.logger != nil {
								ctrl.logger.Warn().Str("target", key.target).Str("readerId", key.readerID).Str("uid", uid).Str("error", errMsg).Msg("failed to write tag AFI in batch operation via API")
							}
						}
					}
				}
			}
		}
	}

	if hadSyncWrite {
		ctrl.broadcastLoanTable(channel)
	}

	data := ctrl.getLoanData(channel)
	if len(writeErrors) > 0 && data.WriteSuccessCount == 0 {
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":       "error",
			"error":        strings.Join(writeErrors, "; "),
			"errors":       writeErrors,
			"afi":          afi,
			"affected":     len(uids),
			"uids":         uids,
			"successCount": 0,
			"errorCount":   data.WriteErrorCount,
			"tags":         data.Tags,
		})
		return
	}

	status := "ok"
	if len(writeErrors) > 0 && data.WriteSuccessCount > 0 {
		status = "partial"
	}

	c.JSON(http.StatusOK, gin.H{
		"status":       status,
		"afi":          afi,
		"affected":     len(uids),
		"uids":         uids,
		"successCount": data.WriteSuccessCount,
		"errorCount":   data.WriteErrorCount,
		"errors":       writeErrors,
		"tags":         data.Tags,
	})
}

func (ctrl *Controller) handleAPIEncodeWrite(c *gin.Context) {
	channel := c.Query("channel")
	var payload WriteTagPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "error": "Ungültiges JSON-Payload: " + err.Error()})
		return
	}

	res, statusCode := ctrl.executeWriteTag(c.Request.Context(), channel, payload)
	c.JSON(statusCode, res)
}

func (ctrl *Controller) handleAPIEncodeClear(c *gin.Context) {
	channel := c.Query("channel")
	var payload WriteTagPayload
	_ = c.ShouldBindJSON(&payload)

	payload.Clear = true
	if payload.AFI == "" {
		payload.AFI = libraryclient.AFIUnsecured
	}

	res, statusCode := ctrl.executeWriteTag(c.Request.Context(), channel, payload)
	c.JSON(statusCode, res)
}

func (ctrl *Controller) handleAPIGetGateAlarms(c *gin.Context) {
	if ctrl.gateAlarmService == nil {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
			"alarms": []GateAlarmItem{},
			"count":  0,
		})
		return
	}
	alarms := ctrl.gateAlarmService.GetAlarms()
	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
		"alarms": alarms,
		"count":  len(alarms),
	})
}

func (ctrl *Controller) handleAPIClearGateAlarms(c *gin.Context) {
	if ctrl.gateAlarmService != nil {
		ctrl.gateAlarmService.ClearAlarms()
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "message": "all gate alarms cleared"})
}

func (ctrl *Controller) handleAPIAckGateAlarm(c *gin.Context) {
	var payload struct {
		ID string `json:"id"`
	}
	_ = c.ShouldBindJSON(&payload)
	if payload.ID == "" {
		payload.ID = c.Query("id")
	}
	if ctrl.gateAlarmService != nil && payload.ID != "" {
		ctrl.gateAlarmService.AcknowledgeAlarm(payload.ID)
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "id": payload.ID})
}
