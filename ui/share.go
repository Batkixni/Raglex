package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"

	"raglex/internal/config"
	"raglex/internal/share"
	rsync "raglex/internal/sync"
)

func (a *App) startShare() {
	name := strings.TrimSpace(a.deviceName)
	if name == "" {
		if host, err := os.Hostname(); err == nil && host != "" {
			name = host
		} else {
			name = "Raglex"
		}
	}
	win := a.win
	node, err := share.Start(share.Options{
		Name: name,
		OnPeers: func() {
			if win != nil {
				win.Update(func() {
					if !a.isClosed() {
						a.bumpModal()
					}
				})
			}
		},
		OnError: func(shareErr error) {
			if win == nil {
				return
			}
			win.Update(func() {
				if a.isClosed() {
					return
				}
				a.status = a.shareErrText(shareErr)
				a.bumpModal()
			})
		},
		Decide: a.decide,
		Take:   a.shareTake,
		Commit: a.shareCommit,
	})
	if node != nil {
		a.mu.Lock()
		a.node = node
		a.mu.Unlock()
	}
	if err != nil || node == nil || !node.DiscoveryOK() {
		a.shareDown = true
		if a.status == "" {
			a.status = a.t("share.unavailable")
		}
	}
}

func (a *App) shareNode() *share.Node {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.node
}

// openShareProject opens the Share modal targeting a Project.
func (a *App) openShareProject(projectID string) {
	if projectID == "" {
		return
	}
	a.shareKind = "project"
	a.shareTargetID = projectID
	a.shareTargetTitle = a.project.Name
	a.cloudShareCode = ""
	a.cloudShareURL = ""
	a.cloudShareProgress = ""
	a.collabLastCode = ""
	a.pubShareURL = ""
	a.shareOpen = true
	a.bumpModal()
}

// openShareFolder opens the Share modal targeting a Folder (and all nested subfolders).
func (a *App) openShareFolder(folderID string) {
	if folderID == "" {
		return
	}
	a.ensureFolderTree()
	f, ok := a.folderByID[folderID]
	if !ok {
		return
	}
	a.shareKind = "folder"
	a.shareTargetID = folderID
	a.shareTargetTitle = f.Name
	a.cloudShareCode = ""
	a.cloudShareURL = ""
	a.cloudShareProgress = ""
	a.collabLastCode = ""
	a.pubShareURL = ""
	a.shareOpen = true
	a.bumpModal()
}

func (a *App) activeShareTarget() (kind, id, title string) {
	if a.shareKind == "folder" && a.shareTargetID != "" {
		title = a.shareTargetTitle
		if f, ok := a.folderByID[a.shareTargetID]; ok {
			title = f.Name
		}
		return "folder", a.shareTargetID, title
	}
	if a.shareKind == "project" && a.shareTargetID != "" {
		title = a.shareTargetTitle
		if title == "" {
			title = a.project.Name
		}
		return "project", a.shareTargetID, title
	}
	if a.projectID != "" {
		return "project", a.projectID, a.project.Name
	}
	return "", "", ""
}

func (a *App) shareModal() {
	c := gui.Current()
	a.styledDialog("share-modal", &a.shareOpen, 540, 0, func(_ gui.Element) {
		gui.Dynamic(func() {
			a.modalRev.Get()
			a.themeRev.Get()
			kind, targetID, targetTitle := a.activeShareTarget()
			if targetID == "" {
				return
			}

			_, cloudTok := a.effectiveSyncEndpoint()
			cloudSignedIn := cloudTok != ""

			gui.Column().Style(s.Padding(18, 18), s.Gap(4)).Children(func() {
				gui.Row().Style(s.Padding(0, 6, 8, 6), s.Gap(10), s.Align(s.Center)).Children(func() {
					headerIcon := iconShare
					if kind == "folder" {
						headerIcon = iconFolder
					}
					gui.Icon(headerIcon).Style(s.Width(17), s.Height(17), s.TextColor(a.pal.ink))
					gui.Text(a.t("share.send")+" · "+targetTitle).Style(s.FontSize(15), s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true))
					a.iconButton("share-close", iconX, a.t("common.close"), false).OnClick(func() {
						a.shareOpen = false
						a.syncFieldsToSignals()
					})
				})

				gui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.chromeHairline()))
				gui.Row().Style(s.Width(s.Fill), s.Padding(8, 6), s.Align(s.Center)).Children(func() {
					gui.Checkbox(a.wireBool(&a.shareFiles), a.t("share.files")).Key("share-files")
				})

				// 1. Raglex Cloud Public Share Code (anyone—even without an account—can download by code).
				a.settingsSection(a.t("share.cloudCard"), a.t("share.cloudCardTip"), true, func() {
					if !cloudSignedIn {
						gui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(10), s.Align(s.Center)).Children(func() {
							gui.Icon(iconCloud).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.inkSecondary))
							gui.Text(a.t("share.cloudSignInNeed")).Style(s.FontSize(12), s.TextColor(a.pal.inkSecondary), s.Grow(1))
							a.arcButton("cloud-share-signin", a.t("share.cloudSignInBtn"), true).OnClick(func() {
								a.shareOpen = false
								a.syncFieldsToSignals()
								a.openSettings(settingsTabAccount)
							})
						})
					} else if a.cloudShareCode != "" {
						code := a.cloudShareCode
						shareURL := a.cloudShareURL
						gui.Column().Style(s.Width(s.Fill), s.Padding(4, 8), s.Gap(8)).Children(func() {
							gui.Row().
								Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Radius(10), s.Align(s.Center), s.Background(a.settingsRowHoverBg())).
								Children(func() {
									gui.Icon(iconCloud).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.controlOn))
									gui.Text(code).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.Grow(1), s.SingleLine(true))
									a.arcButton("cloud-share-copy-code", a.t("share.cloudCopyCode"), true).OnClick(func() {
										c.Clipboard().SetText(code)
										a.notify(a.t("share.codeCopied"))
									})
									if shareURL != "" {
										a.arcButton("cloud-share-copy-url", a.t("share.cloudCopyURL"), false).OnClick(func() {
											c.Clipboard().SetText(shareURL)
											a.notify(a.t("share.cloudURLCopied"))
										})
									}
									a.toolButton("cloud-share-revoke", iconTrash, a.t("share.cloudRevoke"), false).
										Style(s.Padding(4, 8)).
										OnClick(func() { a.revokeCloudPublicShare() })
								})
							if shareURL != "" {
								gui.Text(shareURL).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.Padding(0, 4), s.SingleLine(true))
							}
						})
					} else {
						gui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(10), s.Align(s.Center)).Children(func() {
							gui.Icon(iconCloud).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.inkSecondary))
							if a.cloudShareBusy {
								gui.Spinner()
								msg := a.t("share.cloudPublishing")
								if a.cloudShareProgress != "" {
									msg = a.cloudShareProgress
								}
								gui.Text(msg).Style(s.FontSize(12), s.TextColor(a.pal.inkSecondary), s.Grow(1), s.SingleLine(true))
							} else {
								gui.PrimaryButton(a.t("share.cloudPublish")).Key("cloud-share-publish").
									OnClick(func() { a.startCloudPublicShare(kind, targetID) })
								gui.Spacer()
							}
						})
					}
				})

				// 1.5 Team Collaboration Space (CLB-XXXX-XXXX; shared refs, per-user whiteboards).
				a.settingsSection(a.t("share.collabCard"), a.t("share.collabCardTip"), true, func() {
					if !cloudSignedIn {
						gui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(10), s.Align(s.Center)).Children(func() {
							gui.Icon(iconUser).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.inkSecondary))
							gui.Text(a.t("collab.needCloud")).Style(s.FontSize(12), s.TextColor(a.pal.inkSecondary), s.Grow(1))
							a.arcButton("collab-share-signin", a.t("share.cloudSignInBtn"), true).OnClick(func() {
								a.shareOpen = false
								a.syncFieldsToSignals()
								a.openSettings(settingsTabAccount)
							})
						})
					} else if a.collabLastCode != "" {
						code := a.collabLastCode
						gui.Row().
							Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Radius(10), s.Align(s.Center), s.Background(a.settingsRowHoverBg())).
							Children(func() {
								gui.Icon(iconUser).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.controlOn))
								gui.Text(code).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.Grow(1), s.SingleLine(true))
								a.arcButton("collab-share-copy", a.t("collab.copyCode"), true).OnClick(func() {
									c.Clipboard().SetText(code)
									a.notify(a.t("share.codeCopied"))
								})
							})
					} else {
						gui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(10), s.Align(s.Center)).Children(func() {
							gui.Icon(iconUser).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.inkSecondary))
							if a.collabBusy {
								gui.Spinner()
								gui.Text(a.t("share.cloudPublishing")).Style(s.FontSize(12), s.TextColor(a.pal.inkSecondary), s.Grow(1), s.SingleLine(true))
							} else {
								a.arcButton("collab-share-create", a.t("share.collabCreate"), false).
									Disabled(a.collabBusy).
									OnClick(func() { a.createCollabFromTarget(kind, targetID) })
								gui.Spacer()
							}
						})
					}
				})

				// 2. Same Wi-Fi transfer (auto discovery, zero setup).
				a.settingsSection(a.t("share.lanCard"), "", true, func() {
					node := a.shareNode()
					if node == nil || !node.DiscoveryOK() {
						gui.Text(a.t("share.unavailable")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(4, 10))
					} else {
						peers := node.Peers()
						if len(peers) == 0 {
							gui.Text(a.t("share.none")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(4, 10))
						}
						for _, peer := range peers {
							item := peer
							label := item.Name
							if label == "" {
								label = item.Addr
							}
							a.settingsItemRow("share-row-"+item.ID, iconGlobe, label, "", func() {
								gui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
									gui.Text(item.Addr).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
									gui.PrimaryButton(a.t("share.sendTo")).Disabled(a.shareSending).OnClick(func() {
										a.sendShareTarget(item.Addr, kind, targetID)
									})
								})
							})
						}
					}
				})

				// 3. Cross-network pairing code transfer (Direct DTLS P2P + E2E encrypted blind relay fallback).
				a.settingsSection(a.t("share.codeCard"), a.t("share.codeCardTip"), true, func() {
					gui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(8), s.Align(s.Center)).Children(func() {
						gui.Icon(iconLink).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.inkSecondary))
						if a.pairCode == "" {
							gui.PrimaryButton(a.t("share.createCode")).Key("pair-create").
								Disabled(a.shareSending).
								OnClick(func() { a.startPairSend(kind, targetID) })
						} else {
							gui.Button(a.t("common.cancel")).Key("pair-cancel").OnClick(func() {
								a.cancelPair()
							})
						}
						if a.pairTransport == "p2p" {
							a.pillBadge(a.t("share.modeP2P"), s.Hex("#10B981"), s.RGBA(16, 185, 129, 0.14))
						} else if a.pairTransport == "e2e-relay" {
							a.pillBadge(a.t("share.modeRelay"), s.Hex("#38BDF8"), s.RGBA(56, 189, 248, 0.14))
						}
						gui.Spacer()
						a.toolButton("pair-adv-toggle", iconSliders, a.t("pref.advConn"), a.pairAdvRelayOpen).OnClick(func() {
							a.pairAdvRelayOpen = !a.pairAdvRelayOpen
							a.bumpModal()
						})
					})
					if a.pairAdvRelayOpen {
						a.settingsItemRow("pair-relay", iconGlobe, a.t("pref.advRelay"), a.t("pref.advRelayTip"), func() {
							gui.TextInput(a.wireString(&a.signalURL)).
								Placeholder("http://127.0.0.1:47595").Key("signal-url").
								Style(s.Width(240))
						})
						gui.Row().Style(s.Width(s.Fill), s.Padding(2, 10, 6, 35)).Children(func() {
							gui.Checkbox(a.wireBool(&a.pairForceRelay), a.t("share.forceRelay")).Key("pair-force-relay").OnChange(func() {
								a.syncConfigFromState()
							})
						})
					}
					if a.pairCode != "" {
						code := a.pairCode
						gui.Row().
							Style(s.Padding(8, 10), s.Gap(10), s.Radius(8), s.Align(s.Center), s.Background(a.settingsRowHoverBg())).
							Children(func() {
								gui.Textf(a.t("share.codeWaiting"), code).
									Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.Grow(1))
								a.arcButton("pair-copy", a.t("share.copyCode"), true).OnClick(func() {
									c.Clipboard().SetText(code)
									a.status = a.t("share.codeCopied")
									a.bumpModal()
								})
							})
					}
				})

				// 4. Local Web Share Link (for Projects via built-in Raglex server /s/<id>).
				if kind == "project" {
					a.settingsSection(a.t("share.webCard"), a.t("share.webCardTip"), true, func() {
						gui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(8), s.Align(s.Center)).Children(func() {
							gui.Icon(iconExternal).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.inkSecondary))
							gui.TextInput(a.wireString(&a.pubSharePass)).
								Placeholder(a.t("share.publicPass")).Key("pub-share-pass").
								Style(s.Grow(1))
							a.arcButton("pub-share-create", a.t("share.publicCreate"), false).OnClick(func() {
								if u, err := a.createPublicShareLink("project", targetID, targetTitle, a.pubSharePass, a.shareFiles); err == nil {
									a.pubShareURL = u
									c.Clipboard().SetText(u)
									a.notify(fmt.Sprintf(a.t("share.publicCopied"), u))
									a.bumpModal()
								} else {
									a.notify(err.Error())
								}
							})
						})
						if a.pubShareURL != "" {
							gui.Text(a.pubShareURL).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.Padding(0, 10, 4, 35), s.SingleLine(true))
						}
					})
				}

				if a.status != "" {
					gui.Text(a.status).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.Padding(6, 10, 0, 10))
				}
			})
		})
	})
}

func (a *App) receivePairModal() {
	a.styledDialog("recv-pair-modal", &a.pairRecvOpen, 460, 0, func(_ gui.Element) {
		codeSig := a.wireString(&a.pairRecvCode)
		sigURLSig := a.wireString(&a.signalURL)
		gui.Column().Style(s.Padding(22, 24), s.Gap(14)).Children(func() {
			gui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				gui.Icon(iconLink).Style(s.Width(17), s.Height(17), s.TextColor(a.pal.ink))
				gui.Text(a.t("pref.grpRecv")).Style(s.FontSize(15), s.FontWeight(s.Bold), s.SingleLine(true))
				a.helpTip(a.t("share.recvUnifiedTip"))
				gui.Spacer()
				a.iconButton("recv-pair-x", iconX, a.t("common.close"), false).OnClick(func() {
					a.cancelPair()
					a.pairRecvOpen = false
					a.syncFieldsToSignals()
				})
			})

			gui.Dynamic(func() {
				a.modalRev.Get()
				a.themeRev.Get()
				lanText := a.t("settings.lanOff")
				lanDot := a.pal.inkFaint
				if node := a.shareNode(); node != nil && node.DiscoveryOK() {
					lanText = a.t("settings.lanOK")
					lanDot = s.Hex("#10B981")
				}
				gui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(8), s.Radius(8), s.Background(a.settingsRowHoverBg()), s.Align(s.Center)).Children(func() {
					gui.Box().Style(s.Width(7), s.Height(7), s.Radius(radiusPill), s.Background(lanDot))
					gui.Text(a.t("pref.lanState")).Style(s.FontSize(12), s.TextColor(a.pal.inkSecondary), s.Grow(1), s.SingleLine(true))
					gui.Text(lanText).Style(s.FontSize(11.5), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
				})
			})

			gui.Column().Style(s.Gap(6)).Children(func() {
				a.sectionLabel(a.t("share.receiveByCode"))
				gui.TextInput(codeSig).
					Placeholder(a.t("share.recvUnifiedPlaceholder")).
					OnSubmit(func() {
						a.pairRecvCode = codeSig.Peek()
						a.startPairReceive()
					}).Key("recv-pair-code").
					AutoFocus().
					Style(s.Width(s.Fill))

				gui.Text(a.t("share.recvUnifiedTip")).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.LineHeight(1.4))
			})

			gui.Show(func() bool {
				v := codeSig.Get()
				return !rsync.IsPublicShareCode(v) && !rsync.IsCollabCode(v)
			}, func() {
				gui.Column().Style(s.Gap(6)).Children(func() {
					gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						a.sectionLabel(a.t("pref.advRelay"))
						a.helpTip(a.t("pref.advRelayTip"))
					})
					gui.TextInput(sigURLSig).
						Placeholder("http://127.0.0.1:47595").Key("recv-signal-url").
						Style(s.Width(s.Fill))
				})
			})

			gui.Dynamic(func() {
				a.modalRev.Get()
				a.themeRev.Get()
				if a.pairReceiving && a.cloudShareProgress != "" {
					gui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						gui.Spinner()
						gui.Text(a.cloudShareProgress).Style(s.FontSize(12), s.TextColor(a.pal.inkSecondary), s.Grow(1), s.SingleLine(true))
					})
				} else if a.status != "" {
					gui.Text(a.status).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				}
			})

			gui.Divider()
			gui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				gui.Button(a.t("common.cancel")).Key("recv-pair-close").OnClick(func() {
					a.cancelPair()
					a.pairRecvOpen = false
					a.syncFieldsToSignals()
				})
				gui.Dynamic(func() {
					a.modalRev.Get()
					v := codeSig.Get()
					goLabel := a.t("share.connect")
					if rsync.IsCollabCode(v) {
						goLabel = a.t("collab.joinBtn")
					} else if rsync.IsPublicShareCode(v) {
						goLabel = a.t("share.recvDownloadBtn")
					}
					gui.PrimaryButton(goLabel).Key("recv-pair-go").
						Disabled(a.pairReceiving || a.collabBusy).
						OnClick(func() {
							a.pairRecvCode = codeSig.Peek()
							a.startPairReceive()
						})
				})
			})
		})
	})
}

// startCloudPublicShare publishes the selected Folder or Project to Raglex Cloud
// and displays a public share code that ANY Raglex user can download without an account.
func (a *App) startCloudPublicShare(kind, targetID string) {
	database := a.shareDB.Load()
	if database == nil && a.lib != nil {
		database = a.lib.DB
	}
	serverURL, token := a.effectiveSyncEndpoint()
	if database == nil || a.cloudShareBusy || token == "" || targetID == "" {
		return
	}
	a.cloudShareBusy = true
	a.cloudShareCode = ""
	a.cloudShareURL = ""
	a.cloudShareProgress = a.t("share.cloudPublishing")
	a.bumpModal()
	includeFiles := a.shareFiles
	cfg := rsync.ClientConfig{
		ServerURL: serverURL,
		Token:     token,
		DeviceID:  strings.TrimSpace(a.deviceName),
	}
	win := a.win
	run := func() {
		var lastPush time.Time
		res, err := rsync.PublishPublicShare(context.Background(), cfg, database, kind, targetID, includeFiles, func(p rsync.SyncProgress) {
			now := time.Now()
			if p.Total > 0 && p.Done < p.Total && now.Sub(lastPush) < 80*time.Millisecond {
				return
			}
			lastPush = now
			msg := a.t("share.cloudPublishing")
			if p.Stage == "uploading" && p.Total > 0 {
				msg = fmt.Sprintf("%s (%d / %d) %s", a.t("sync.stage.uploading"), p.Done, p.Total, p.Current)
			}
			apply := func() {
				a.cloudShareProgress = msg
				a.bumpModal()
			}
			if win == nil {
				apply()
				return
			}
			win.Update(func() {
				if !a.isClosed() {
					apply()
				}
			})
		})
		finish := func() {
			a.cloudShareBusy = false
			a.cloudShareProgress = ""
			if err != nil {
				a.status = err.Error()
				a.notify(err.Error())
				a.bumpModal()
				return
			}
			a.cloudShareCode = res.Code
			a.cloudShareURL = res.URL
			a.status = fmt.Sprintf(a.t("share.cloudPublished"), res.Code)
			a.notify(a.status)
			a.bumpModal()
		}
		if win == nil {
			finish()
			return
		}
		win.Update(func() {
			if !a.isClosed() {
				finish()
			}
		})
	}
	if win == nil {
		run()
		return
	}
	go run()
}

func (a *App) revokeCloudPublicShare() {
	code := a.cloudShareCode
	serverURL, token := a.effectiveSyncEndpoint()
	if code == "" || token == "" {
		return
	}
	cfg := rsync.ClientConfig{ServerURL: serverURL, Token: token}
	win := a.win
	run := func() {
		err := rsync.RevokePublicShare(context.Background(), cfg, code)
		finish := func() {
			if err != nil {
				a.notify(err.Error())
				return
			}
			a.cloudShareCode = ""
			a.cloudShareURL = ""
			a.notify(a.t("share.cloudRevoked"))
			a.bumpModal()
		}
		if win == nil {
			finish()
			return
		}
		win.Update(func() {
			if !a.isClosed() {
				finish()
			}
		})
	}
	if win == nil {
		run()
		return
	}
	go run()
}

// startCloudPublicDownload downloads a public share from Raglex Cloud using ONLY
// its share code — works even for users who have NEVER registered or signed in!
func (a *App) startCloudPublicDownload(rawCode string) {
	database := a.shareDB.Load()
	if database == nil && a.lib != nil {
		database = a.lib.DB
	}
	if database == nil || a.pairReceiving {
		return
	}
	serverURL := config.DefaultCloudEndpoint
	if a.syncProvider == "selfhost" && strings.TrimSpace(a.syncServerURL) != "" {
		serverURL = strings.TrimSpace(a.syncServerURL)
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	if a.pairCancel != nil {
		a.pairCancel()
	}
	a.pairCancel = cancel
	a.mu.Unlock()

	a.pairReceiving = true
	a.cloudShareProgress = a.t("share.cloudDownloading")
	a.status = a.cloudShareProgress
	a.syncBusy = true
	a.syncStage = "downloading"
	a.syncDone = 0
	a.syncTotal = 0
	a.syncCurrent = rsync.NormalizePublicShareCode(rawCode)
	a.bumpModal()
	a.bumpNav()
	win := a.win

	run := func() {
		defer cancel()
		var lastPush time.Time
		res, err := rsync.DownloadPublicShare(ctx, serverURL, rawCode, database, func(p rsync.SyncProgress) {
			now := time.Now()
			if p.Total > 0 && p.Done < p.Total && now.Sub(lastPush) < 80*time.Millisecond {
				return
			}
			lastPush = now
			prog := p
			apply := func() {
				a.syncStage = prog.Stage
				a.syncDone = prog.Done
				a.syncTotal = prog.Total
				a.syncCurrent = prog.Current
				if prog.Stage == "downloading" && prog.Total > 0 {
					a.cloudShareProgress = fmt.Sprintf("%s (%d / %d) %s", a.t("sync.stage.downloading"), prog.Done, prog.Total, prog.Current)
				} else {
					a.cloudShareProgress = a.t("share.cloudDownloading")
				}
				a.bumpModal()
				a.bumpNav()
			}
			if win == nil {
				apply()
				return
			}
			win.Update(func() {
				if !a.isClosed() {
					apply()
				}
			})
		})
		finish := func() {
			a.mu.Lock()
			a.pairCancel = nil
			a.mu.Unlock()
			a.pairReceiving = false
			a.cloudShareProgress = ""
			a.syncBusy = false
			a.syncStage = ""
			a.syncDone = 0
			a.syncTotal = 0
			a.syncCurrent = ""
			if err != nil {
				if errors.Is(err, context.Canceled) {
					a.status = ""
					a.bumpModal()
					a.bumpNav()
					return
				}
				a.status = err.Error()
				a.notify(err.Error())
				a.bumpModal()
				a.bumpNav()
				return
			}
			a.pairRecvCode = ""
			a.pairRecvOpen = false
			a.reload()
			if res.Kind == "folder" && res.TargetID != "" {
				a.sidebarBrowseMode = "folders"
				a.handleNav("folder:" + res.TargetID)
			} else if res.TargetID != "" {
				a.openProject(res.TargetID)
			}
			msg := fmt.Sprintf(a.t("share.cloudDownloaded"), res.Title, res.AssetsCount)
			a.status = msg
			a.notify(msg)
			a.bumpUI()
		}
		if win == nil {
			finish()
			return
		}
		win.Update(func() {
			if !a.isClosed() {
				finish()
			}
		})
	}
	if win == nil {
		run()
		return
	}
	go run()
}

func (a *App) saveSignalURL() string {
	url := trim(a.signalURL)
	if url == "" && trim(a.syncServerURL) != "" {
		url = trim(a.syncServerURL)
		a.signalURL = url
	}
	if url != a.cfg.SignalingURL {
		a.cfg.SignalingURL = url
		if a.win != nil {
			_ = config.Save(a.cfg)
		}
	}
	return url
}

func (a *App) cancelPair() {
	a.mu.Lock()
	cancel := a.pairCancel
	a.pairCancel = nil
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.pairCode = ""
	a.shareSending = false
	a.pairReceiving = false
	a.cloudShareProgress = ""
	a.bumpModal()
}

func (a *App) startPairSend(kind, targetID string) {
	database := a.shareDB.Load()
	if database == nil || a.shareSending || a.win == nil || targetID == "" {
		return
	}
	sigURL := a.saveSignalURL()
	if sigURL == "" {
		a.pairAdvRelayOpen = true
		a.status = a.t("share.needSignal")
		return
	}
	name, err := os.Hostname()
	if err != nil || name == "" {
		name = "Raglex"
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	if a.pairCancel != nil {
		a.pairCancel()
	}
	a.pairCancel = cancel
	a.mu.Unlock()

	a.shareSending = true
	a.pairCode = ""
	a.pairTransport = ""
	a.status = a.t("share.sending")
	a.bumpModal()
	include := a.shareFiles
	forceRelay := a.pairForceRelay
	win := a.win
	go func() {
		defer cancel()
		var (
			bundle share.Bundle
			files  map[string]string
			err    error
		)
		if kind == "folder" {
			bundle, files, err = share.ExportFolder(database, targetID, include)
		} else {
			bundle, files, err = share.Export(database, targetID, include)
		}
		if err == nil {
			err = share.PairSend(ctx, share.PairOptions{
				SignalingURL: sigURL,
				Name:         name,
				ForceRelay:   forceRelay,
				OnTransport: func(mode string) {
					win.Update(func() {
						if !a.isClosed() {
							a.pairTransport = mode
							a.bumpModal()
						}
					})
				},
			}, bundle, files, func(code string) {
				win.Update(func() {
					if a.isClosed() {
						return
					}
					a.pairCode = code
					a.bumpModal()
				})
			})
		}
		sendErr := err
		win.Update(func() {
			a.mu.Lock()
			a.pairCancel = nil
			a.mu.Unlock()
			a.shareSending = false
			a.pairCode = ""
			if a.isClosed() {
				return
			}
			if sendErr == nil {
				a.status = a.t("share.sent")
				a.bumpModal()
				return
			}
			if errors.Is(sendErr, context.Canceled) {
				a.status = ""
				a.bumpModal()
				return
			}
			a.status = a.shareErrText(sendErr)
			a.bumpModal()
		})
	}()
}

func (a *App) startPairReceive() {
	// Automatically detect Collaboration invite codes (CLB-XXXX-XXXX).
	if rsync.IsCollabCode(a.pairRecvCode) {
		a.joinCollabByCode(a.pairRecvCode)
		return
	}
	// Automatically detect Raglex Cloud Public Share codes (SHR-XXXX-XXXX or /s/SHR-...)
	// and download directly without requiring any account or login!
	if rsync.IsPublicShareCode(a.pairRecvCode) {
		a.startCloudPublicDownload(a.pairRecvCode)
		return
	}

	database := a.shareDB.Load()
	if database == nil || a.pairReceiving || a.win == nil {
		return
	}
	sigURL := a.saveSignalURL()
	if sigURL == "" {
		a.status = a.t("share.needSignal")
		return
	}
	code := share.NormalizeCode(a.pairRecvCode)
	if len(code) < 4 {
		a.status = a.t("share.badCode")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	if a.pairCancel != nil {
		a.pairCancel()
	}
	a.pairCancel = cancel
	a.mu.Unlock()

	a.pairReceiving = true
	a.pairTransport = ""
	a.status = a.t("share.connecting")
	a.bumpModal()
	forceRelay := a.pairForceRelay
	win := a.win
	go func() {
		defer cancel()
		_, recvErr := share.PairReceive(ctx, share.PairOptions{
			SignalingURL: sigURL,
			ForceRelay:   forceRelay,
			OnTransport: func(mode string) {
				win.Update(func() {
					if !a.isClosed() {
						a.pairTransport = mode
						a.bumpModal()
					}
				})
			},
		}, code, a.decide, a.shareTake, a.shareCommit)
		win.Update(func() {
			a.mu.Lock()
			a.pairCancel = nil
			a.mu.Unlock()
			a.pairReceiving = false
			if a.isClosed() {
				return
			}
			if recvErr == nil {
				a.pairRecvCode = ""
				a.pairRecvOpen = false
				a.bumpModal()
				return
			}
			if errors.Is(recvErr, context.Canceled) {
				a.status = ""
				a.bumpModal()
				return
			}
			a.status = a.shareErrText(recvErr)
			a.bumpModal()
		})
	}()
}

func (a *App) sendShareTarget(addr, kind, targetID string) {
	node := a.shareNode()
	database := a.shareDB.Load()
	if node == nil || database == nil || a.shareSending || a.win == nil || addr == "" || targetID == "" {
		return
	}
	a.shareSending = true
	a.status = a.t("share.sending")
	a.bumpModal()
	include := a.shareFiles
	win := a.win
	go func() {
		var (
			bundle share.Bundle
			files  map[string]string
			err    error
		)
		if kind == "folder" {
			bundle, files, err = share.ExportFolder(database, targetID, include)
		} else {
			bundle, files, err = share.Export(database, targetID, include)
		}
		if err == nil {
			err = node.Send(context.Background(), addr, bundle, files)
		}
		sendErr := err
		win.Update(func() {
			a.shareSending = false
			if a.isClosed() {
				return
			}
			if sendErr == nil {
				a.status = a.t("share.sent")
				a.bumpModal()
				return
			}
			a.status = a.shareErrText(sendErr)
			a.bumpModal()
		})
	}()
}

func (a *App) decide(ctx context.Context, from string, bundle share.Bundle) bool {
	if a.win == nil || a.shareDB.Load() == nil {
		return false
	}
	a.mu.Lock()
	if a.closed || a.shareAsking {
		a.mu.Unlock()
		return false
	}
	a.shareAsking = true
	win := a.win
	a.mu.Unlock()

	result := make(chan bool, 1)
	win.Update(func() {
		a.mu.Lock()
		asking := a.shareAsking && !a.closed
		a.mu.Unlock()
		if !asking || a.shareDB.Load() == nil || a.askOpen {
			a.clearShareAsking()
			select {
			case result <- false:
			default:
			}
			return
		}
		title := bundle.DisplayName()
		body := fmt.Sprintf(a.t("share.incomingMeta"), from, title)
		if len(bundle.Files) > 0 {
			body = fmt.Sprintf(a.t("share.incomingFiles"), from, title, len(bundle.Files))
		}
		a.askBoth(a.t("share.incoming"), body, a.t("share.accept"), func() {
			a.status = a.t("share.receiving")
			a.answerShare(result, true)
		}, func() {
			a.answerShare(result, false)
		})
	})
	select {
	case ok := <-result:
		return ok
	case <-ctx.Done():
		a.clearShareAsking()
		win.Update(func() {
			a.mu.Lock()
			asking := a.shareAsking
			a.mu.Unlock()
			if !asking {
				a.askOpen = false
				a.askFn = nil
				a.askCancel = nil
				a.bumpModal()
			}
		})
		return false
	}
}

func (a *App) answerShare(result chan bool, ok bool) {
	a.clearShareAsking()
	select {
	case result <- ok:
	default:
	}
}

func (a *App) clearShareAsking() {
	a.mu.Lock()
	a.shareAsking = false
	a.mu.Unlock()
}

func (a *App) shareTake(hash, name string, r io.Reader) (string, error) {
	database := a.shareDB.Load()
	if database == nil || a.isClosed() {
		_, _ = io.Copy(io.Discard, r)
		return "", share.ErrClosed
	}
	return share.SaveFile(database.FilesDir(), name, r)
}

func (a *App) shareCommit(bundle share.Bundle, paths map[string]string) (string, error) {
	database := a.shareDB.Load()
	if database == nil || a.isClosed() {
		return "", share.ErrClosed
	}
	id, err := share.Apply(database, bundle, paths)
	if err != nil {
		return "", err
	}
	if a.win != nil {
		win := a.win
		isFolder := bundle.Kind == "folder"
		win.Update(func() {
			if a.isClosed() || a.lib == nil {
				return
			}
			if isFolder {
				a.reload()
				a.sidebarBrowseMode = "folders"
				a.handleNav("folder:" + id)
			} else {
				a.openProject(id)
			}
			a.status = a.t("share.received")
			a.bumpUI()
		})
	}
	return id, nil
}

func (a *App) shareErrText(err error) string {
	switch {
	case errors.Is(err, share.ErrDeclined):
		return a.t("share.declined")
	case errors.Is(err, share.ErrInterrupted):
		return a.t("share.interrupted")
	case errors.Is(err, share.ErrNoSignaling):
		return a.t("share.needSignal")
	case errors.Is(err, share.ErrRoomNotFound), errors.Is(err, share.ErrBadCode):
		return a.t("share.badCode")
	case errors.Is(err, share.ErrRoomClaimed):
		return a.t("share.codeClaimed")
	case err == nil:
		return ""
	default:
		return err.Error()
	}
}
