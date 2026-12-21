import QtQuick
import qs.Commons
import qs.Ui
import "." as Qcy

Panel {
  id: root
  moduleName: "hamid.qcy"
  ipcTarget: "hamid.qcy"
  manageIpc: false

  property var anchorItem: null
  property var hostWidget: null
  readonly property var barIdentity: hostWidget || root
  readonly property color contentForeground: bar ? bar.foreground : Color.foreground
  readonly property color dimForeground: Qt.darker(contentForeground, 1.55)
  readonly property string contentFontFamily: bar ? bar.fontFamily : Style.font.family
  readonly property bool showBattery: setting("showBattery", true) === true
  readonly property bool showMode: setting("showMode", false) === true
  property bool gesturesOpen: false
  property bool eqOpen: false
  property bool deviceOpen: false

  function open() { root.controller.show() }
  function close() { root.controller.hide() }
  function toggle() { if (root.opened) root.close(); else root.open() }

  function switchPanel(direction) {
    if (root.bar && typeof root.bar.switchPanelFrom === "function")
      return root.bar.switchPanelFrom(root.barIdentity, direction)
    return false
  }

  function updateSetting(key, value) {
    var entry = { id: root.moduleName }
    for (var existing in root.settings)
      if (existing !== "id") entry[existing] = root.settings[existing]
    entry[key] = value
    root.settings = entry
    if (root.hostWidget && "settings" in root.hostWidget)
      root.hostWidget.settings = entry
    if (root.bar && root.bar.shell && typeof root.bar.shell.updateEntryInline === "function")
      root.bar.shell.updateEntryInline(root.moduleName, entry)
  }

  function batteryText(key, chargeKey) {
    var battery = Qcy.QcyState.battery || {}
    var level = battery[key]
    if (typeof level !== "number") return "—"
    return level + "%" + (battery[chargeKey] === true ? " 󰚥" : "")
  }

  function autoOffValue() {
    var ap = Qcy.QcyState.autoPowerOff
    if (!ap || ap.disabled) return "off"
    return String(ap.minutes)
  }

  readonly property string heroMeta: {
    var state = Qcy.QcyState
    if (!state.connected) return "Not connected"
    if (!state.control) return "Connecting to controls…"
    var s = state.modeLabel(state.shownMode)
    if (state.anc) {
      if (state.shownMode === "anc" && state.anc.scene)
        s += " · " + state.anc.scene.charAt(0).toUpperCase() + state.anc.scene.slice(1)
      else if (state.shownMode === "transparency" && state.anc.scene === "vocal")
        s += " · Vocal"
      if (state.anc.maxLevel > 0 && state.shownMode !== "off" && state.shownMode !== "adaptive")
        s += " L" + state.anc.level + "/" + state.anc.maxLevel
    }
    return s
  }

  component Chip: Button {
    required property var modelData
    bordered: true
    foreground: root.contentForeground
    fontFamily: root.contentFontFamily
    fontSize: Style.font.bodySmall
  }

  component SettingRow: Item {
    property string label: ""
    property bool checked: false
    signal toggled()

    width: parent ? parent.width : 0
    implicitHeight: Math.max(rowLabel.implicitHeight, rowSwitch.implicitHeight)
    opacity: enabled ? 1.0 : 0.4

    Text {
      id: rowLabel
      text: parent.label
      color: root.contentForeground
      font.family: root.contentFontFamily
      font.pixelSize: Style.font.bodySmall
      anchors.left: parent.left
      anchors.verticalCenter: parent.verticalCenter
    }

    ToggleSwitch {
      id: rowSwitch
      checked: parent.checked
      foreground: root.contentForeground
      anchors.right: parent.right
      anchors.verticalCenter: parent.verticalCenter
      onToggled: parent.toggled()
    }
  }

  KeyboardPanel {
    id: panel
    anchorItem: root.anchorItem
    owner: root.hostWidget || root
    bar: root.bar
    open: root.opened
    focusTarget: keyCatcher
    contentWidth: panel.fittedContentWidth(Math.max(Style.space(410), modeGroup.implicitWidth))
    contentHeight: panel.fittedContentHeight(Math.min(column.implicitHeight, Style.space(620)))

    PanelKeyCatcher {
      id: keyCatcher
      anchors.fill: parent
      onCloseRequested: root.close()
      onTabRequested: function(direction) { root.switchPanel(direction) }

      Flickable {
        anchors.fill: parent
        contentWidth: width
        contentHeight: column.implicitHeight
        clip: true
        boundsBehavior: Flickable.StopAtBounds

        Column {
          id: column
          width: parent.width
          spacing: Style.space(16)

          PanelHero {
            width: parent.width
            title: Qcy.QcyState.deviceName || "QCY"
            meta: root.heroMeta
            detail: Qcy.QcyState.control ? Qcy.QcyState.firmware : ""
            foreground: root.contentForeground
            fontFamily: root.contentFontFamily
            iconOpacity: Qcy.QcyState.control ? 1.0 : 0.5
            iconComponent: Component {
              Text {
                text: Qcy.QcyState.modeGlyph(Qcy.QcyState.shownMode)
                color: root.contentForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.display
                renderType: Text.NativeRendering
              }
            }
          }

          Column {
            width: parent.width
            spacing: Style.space(6)
            visible: Qcy.QcyState.connected

            PanelSectionHeader {
              width: parent.width
              text: "Battery"
              foreground: root.contentForeground
              fontFamily: root.contentFontFamily
            }

            Row {
              id: batteryRow
              width: parent.width
              spacing: Style.space(18)

              Repeater {
                model: [
                  { label: "Left", key: "left", charge: "leftCharging" },
                  { label: "Right", key: "right", charge: "rightCharging" },
                  { label: "Case", key: "case", charge: "caseCharging" }
                ]

                delegate: Column {
                  required property var modelData
                  width: (batteryRow.width - batteryRow.spacing * 2) / 3
                  spacing: Style.space(2)

                  Text {
                    text: modelData.label
                    color: root.dimForeground
                    font.family: root.contentFontFamily
                    font.pixelSize: Style.font.caption
                  }

                  Text {
                    text: root.batteryText(modelData.key, modelData.charge)
                    color: root.contentForeground
                    font.family: root.contentFontFamily
                    font.pixelSize: Style.font.body
                  }
                }
              }
            }
          }

          Column {
            width: parent.width
            spacing: Style.space(6)
            visible: Qcy.QcyState.control

            PanelSectionHeader {
              width: parent.width
              text: "Noise control"
              foreground: root.contentForeground
              fontFamily: root.contentFontFamily
            }

            Row {
              id: modeGroup
              spacing: Style.spacing.sm

              Repeater {
                model: Qcy.QcyState.modes
                Chip {
                  text: modelData.glyph + "  " + modelData.label
                  selected: modelData.value === Qcy.QcyState.shownMode
                  onClicked: Qcy.QcyState.setMode(modelData.value)
                }
              }
            }

            // 5 ANC modes: 3 adjustable scenes (Indoor/Commute/Noisy), Wind, Adaptive.
            Flow {
              width: parent.width
              spacing: Style.spacing.sm
              visible: Qcy.QcyState.shownMode === "anc" || Qcy.QcyState.shownMode === "adaptive"

              Repeater {
                model: Qcy.QcyState.ancScenes
                Chip {
                  text: modelData.label
                  selected: Qcy.QcyState.anc && Qcy.QcyState.anc.modeId === 1 && Qcy.QcyState.anc.subScene === modelData.subScene
                  onClicked: Qcy.QcyState.setAncScene(modelData.value)
                }
              }
            }

            // Transparency variants: Ambient (levels 1-6) vs Vocal enhance.
            Row {
              spacing: Style.spacing.sm
              visible: Qcy.QcyState.shownMode === "transparency"

              Repeater {
                model: Qcy.QcyState.transparencyVariants
                Chip {
                  text: modelData.label
                  selected: Qcy.QcyState.anc && Qcy.QcyState.anc.modeId === 3 && Qcy.QcyState.anc.subScene === modelData.subScene
                  onClicked: Qcy.QcyState.setTransparency(modelData.value, Qcy.QcyState.anc ? Qcy.QcyState.anc.level : 1)
                }
              }
            }

            Item {
              width: parent.width
              height: Style.spacing.controlHeight
              visible: Qcy.QcyState.anc !== null && Qcy.QcyState.anc.maxLevel > 0
                && (Qcy.QcyState.shownMode === "anc" || Qcy.QcyState.shownMode === "transparency")

              Text {
                id: ancSceneLabel
                text: Qcy.QcyState.shownMode === "transparency" ? "Transparency level" : "ANC strength"
                color: root.contentForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.bodySmall
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
              }

              PanelSlider {
                id: ancLevelSlider
                bar: root.bar
                anchors.left: ancSceneLabel.right
                anchors.leftMargin: Style.space(12)
                anchors.right: ancLevelValue.left
                anchors.rightMargin: Style.space(8)
                anchors.verticalCenter: parent.verticalCenter
                minimum: Qcy.QcyState.anc ? Qcy.QcyState.anc.minLevel : 0
                maximum: Qcy.QcyState.anc ? Qcy.QcyState.anc.maxLevel : 2
                step: 1
                value: Qcy.QcyState.anc ? Qcy.QcyState.anc.level : 0
                onReleased: function(v) {
                  var anc = Qcy.QcyState.anc
                  if (!anc) return
                  if (Qcy.QcyState.shownMode === "transparency")
                    Qcy.QcyState.setTransparency("ambient", v)
                  else
                    Qcy.QcyState.setMode("anc", anc.subScene, v)
                }
              }

              Text {
                id: ancLevelValue
                width: Style.space(36)
                horizontalAlignment: Text.AlignRight
                text: {
                  var anc = Qcy.QcyState.anc
                  var cur = Math.round(ancLevelSlider.dragging ? ancLevelSlider.liveValue : (anc ? anc.level : 0))
                  return cur + "/" + (anc ? anc.maxLevel : 2)
                }
                color: root.dimForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.bodySmall
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
              }
            }
          }

          Column {
            width: parent.width
            spacing: Style.space(6)
            visible: Qcy.QcyState.control

            PanelSectionHeader {
              width: parent.width
              text: "Controls"
              foreground: root.contentForeground
              fontFamily: root.contentFontFamily
            }

            Repeater {
              model: Qcy.QcyState.switchList
              SettingRow {
                required property var modelData
                visible: typeof Qcy.QcyState.switches[modelData.value] === "boolean"
                label: modelData.label
                checked: Qcy.QcyState.switches[modelData.value] === true
                onToggled: Qcy.QcyState.setSwitch(modelData.value, !checked)
              }
            }

            Item {
              width: parent.width
              height: Style.spacing.controlHeight
              visible: Qcy.QcyState.inEarSensitivity !== null

              Text {
                id: sensLabel
                text: "In-ear sensitivity"
                color: root.contentForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.bodySmall
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
              }

              PanelSlider {
                id: sensSlider
                bar: root.bar
                anchors.left: sensLabel.right
                anchors.leftMargin: Style.space(12)
                anchors.right: sensValue.left
                anchors.rightMargin: Style.space(8)
                anchors.verticalCenter: parent.verticalCenter
                minimum: 1
                maximum: 5
                step: 1
                value: Qcy.QcyState.inEarSensitivity || 1
                onReleased: function(v) { Qcy.QcyState.setInEarSens(v) }
              }

              Text {
                id: sensValue
                width: Style.space(28)
                horizontalAlignment: Text.AlignRight
                text: Math.round(sensSlider.dragging ? sensSlider.liveValue : (Qcy.QcyState.inEarSensitivity || 0))
                color: root.dimForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.bodySmall
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
              }
            }

            Item {
              width: parent.width
              height: Style.spacing.controlHeight
              visible: Qcy.QcyState.promptVolume !== null

              Text {
                id: promptLabel
                text: "Prompt volume"
                color: root.contentForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.bodySmall
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
              }

              PanelSlider {
                id: promptSlider
                bar: root.bar
                anchors.left: promptLabel.right
                anchors.leftMargin: Style.space(12)
                anchors.right: promptValue.left
                anchors.rightMargin: Style.space(8)
                anchors.verticalCenter: parent.verticalCenter
                minimum: 0
                maximum: Qcy.QcyState.promptVolume ? Qcy.QcyState.promptVolume.max : 15
                step: 1
                value: Qcy.QcyState.promptVolume ? Qcy.QcyState.promptVolume.level : 0
                onReleased: function(v) { Qcy.QcyState.setPromptVolume(v) }
              }

              Text {
                id: promptValue
                width: Style.space(40)
                horizontalAlignment: Text.AlignRight
                text: Math.round(promptSlider.dragging ? promptSlider.liveValue : (Qcy.QcyState.promptVolume ? Qcy.QcyState.promptVolume.level : 0))
                  + "/" + (Qcy.QcyState.promptVolume ? Qcy.QcyState.promptVolume.max : 15)
                color: root.dimForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.bodySmall
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
              }
            }

            Item {
              width: parent.width
              height: Style.spacing.controlHeight
              visible: Qcy.QcyState.balance !== null

              Text {
                id: balLabel
                text: "L/R balance"
                color: root.contentForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.bodySmall
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
              }

              PanelSlider {
                id: balSlider
                bar: root.bar
                anchors.left: balLabel.right
                anchors.leftMargin: Style.space(12)
                anchors.right: balValue.left
                anchors.rightMargin: Style.space(8)
                anchors.verticalCenter: parent.verticalCenter
                minimum: 0
                maximum: 100
                step: 1
                value: Qcy.QcyState.balance !== null ? Qcy.QcyState.balance : 50
                onReleased: function(v) { Qcy.QcyState.setBalance(v) }
              }

              Text {
                id: balValue
                width: Style.space(36)
                horizontalAlignment: Text.AlignRight
                text: Math.round(balSlider.dragging ? balSlider.liveValue : (Qcy.QcyState.balance !== null ? Qcy.QcyState.balance : 50))
                color: root.dimForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.bodySmall
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
              }
            }

            Item {
              width: parent.width
              height: Style.spacing.controlHeight
              visible: Qcy.QcyState.volume !== null

              Text {
                id: volLabel
                text: "Bud volume"
                color: root.contentForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.bodySmall
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
              }

              PanelSlider {
                id: volSlider
                bar: root.bar
                anchors.left: volLabel.right
                anchors.leftMargin: Style.space(12)
                anchors.right: volValue.left
                anchors.rightMargin: Style.space(8)
                anchors.verticalCenter: parent.verticalCenter
                minimum: 0
                maximum: Qcy.QcyState.volume && Qcy.QcyState.volume.max > 0 ? Qcy.QcyState.volume.max : 15
                step: 1
                value: Qcy.QcyState.volume ? Qcy.QcyState.volume.left : 0
                onReleased: function(v) { Qcy.QcyState.setVolume(v) }
              }

              Text {
                id: volValue
                width: Style.space(44)
                horizontalAlignment: Text.AlignRight
                text: Math.round(volSlider.dragging ? volSlider.liveValue : (Qcy.QcyState.volume ? Qcy.QcyState.volume.left : 0))
                  + "/" + (Qcy.QcyState.volume ? Qcy.QcyState.volume.max : 15)
                color: root.dimForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.bodySmall
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
              }
            }

            Item {
              width: parent.width
              height: Style.spacing.controlHeight
              visible: Qcy.QcyState.autoPowerOff !== null

              Text {
                text: "Auto power-off"
                color: root.contentForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.bodySmall
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
              }

              Dropdown {
                width: Style.space(130)
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                showLabel: false
                fontFamily: root.contentFontFamily
                options: Qcy.QcyState.autoOffOptions
                value: root.autoOffValue()
                onChanged: function(v) {
                  value = Qt.binding(function() { return root.autoOffValue() })
                  if (v !== root.autoOffValue()) Qcy.QcyState.setAutoOff(v)
                }
              }
            }
          }

          Column {
            width: parent.width
            spacing: Style.space(6)
            visible: Qcy.QcyState.control && Qcy.QcyState.eq !== null

            PanelSectionHeader {
              width: parent.width
              text: (root.eqOpen ? "▾ " : "▸ ") + "Parametric EQ"
              foreground: root.contentForeground
              fontFamily: root.contentFontFamily

              MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: root.eqOpen = !root.eqOpen
              }
            }

            Column {
              visible: root.eqOpen
              width: parent.width
              spacing: Style.space(4)

              Text {
                text: {
                  var eq = Qcy.QcyState.eq
                  if (!eq) return ""
                  return "Type " + eq.type + " · Master gain " + eq.masterGain.toFixed(2) + " dB · "
                    + (eq.bands ? eq.bands.length : 0) + "/" + eq.totalSlots + " bands"
                }
                color: root.dimForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.caption
              }

              Repeater {
                model: Qcy.QcyState.eq && Qcy.QcyState.eq.bands ? Qcy.QcyState.eq.bands : []
                Text {
                  required property var modelData
                  text: modelData.freq + " Hz   " + (modelData.gain >= 0 ? "+" : "") + modelData.gain.toFixed(2)
                    + " dB   Q=" + modelData.q.toFixed(2) + "   T" + modelData.type
                  color: root.contentForeground
                  font.family: root.contentFontFamily
                  font.pixelSize: Style.font.caption
                }
              }

              Button {
                text: "Reset EQ to flat"
                bordered: true
                foreground: root.contentForeground
                fontFamily: root.contentFontFamily
                fontSize: Style.font.bodySmall
                onClicked: Qcy.QcyState.resetEQ()
              }
            }
          }

          Column {
            width: parent.width
            spacing: Style.space(6)
            visible: Qcy.QcyState.control && Object.keys(Qcy.QcyState.keys).length > 0

            PanelSectionHeader {
              width: parent.width
              text: (root.gesturesOpen ? "▾ " : "▸ ") + "Gestures"
              foreground: root.contentForeground
              fontFamily: root.contentFontFamily

              MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: root.gesturesOpen = !root.gesturesOpen
              }
            }

            Repeater {
              model: root.gesturesOpen ? Qcy.QcyState.gestureList : []
              Item {
                required property var modelData
                width: parent.width
                height: Style.spacing.controlHeight

                Text {
                  text: modelData.label
                  color: root.contentForeground
                  font.family: root.contentFontFamily
                  font.pixelSize: Style.font.bodySmall
                  anchors.left: parent.left
                  anchors.verticalCenter: parent.verticalCenter
                }

                Dropdown {
                  width: Style.space(170)
                  anchors.right: parent.right
                  anchors.verticalCenter: parent.verticalCenter
                  showLabel: false
                  fontFamily: root.contentFontFamily
                  options: Qcy.QcyState.actionList
                  value: Qcy.QcyState.keys[modelData.value] || ""
                  onChanged: function(action) {
                    value = Qt.binding(function() { return Qcy.QcyState.keys[modelData.value] || "" })
                    if (action !== Qcy.QcyState.keys[modelData.value])
                      Qcy.QcyState.setKey(modelData.value, action)
                  }
                }
              }
            }
          }

          Column {
            width: parent.width
            spacing: Style.space(6)
            visible: Qcy.QcyState.control

            PanelSectionHeader {
              width: parent.width
              text: (root.deviceOpen ? "▾ " : "▸ ") + "Device"
              foreground: root.contentForeground
              fontFamily: root.contentFontFamily

              MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: root.deviceOpen = !root.deviceOpen
              }
            }

            Column {
              visible: root.deviceOpen
              width: parent.width
              spacing: Style.space(6)

              Text {
                text: "BLE: " + Qcy.QcyState.address
                  + (Qcy.QcyState.firmwareLeft ? " · L " + Qcy.QcyState.firmwareLeft + " / R " + Qcy.QcyState.firmwareRight : "")
                color: root.dimForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.caption
              }

              Text {
                text: "Voice lang: " + (Qcy.QcyState.voiceLang || "—")
                  + (Qcy.QcyState.standbyRaw ? " · Standby: 0x" + Qcy.QcyState.standbyRaw : "")
                color: root.dimForeground
                font.family: root.contentFontFamily
                font.pixelSize: Style.font.caption
              }

              Item {
                width: parent.width
                height: Style.spacing.controlHeight

                Text {
                  id: nameLabel
                  text: "Name"
                  color: root.contentForeground
                  font.family: root.contentFontFamily
                  font.pixelSize: Style.font.bodySmall
                  anchors.left: parent.left
                  anchors.verticalCenter: parent.verticalCenter
                }

                Rectangle {
                  anchors.left: nameLabel.right
                  anchors.leftMargin: Style.space(10)
                  anchors.right: renameBtn.left
                  anchors.rightMargin: Style.space(8)
                  anchors.verticalCenter: parent.verticalCenter
                  height: Style.space(26)
                  color: "transparent"
                  border.color: root.dimForeground
                  border.width: 1
                  radius: Style.space(4)

                  TextInput {
                    id: nameInput
                    anchors.fill: parent
                    anchors.leftMargin: Style.space(6)
                    anchors.rightMargin: Style.space(6)
                    verticalAlignment: Text.AlignVCenter
                    color: root.contentForeground
                    font.family: root.contentFontFamily
                    font.pixelSize: Style.font.bodySmall
                    text: Qcy.QcyState.deviceName
                    maximumLength: 32
                    clip: true
                    onAccepted: Qcy.QcyState.setDeviceName(text)
                  }
                }

                Button {
                  id: renameBtn
                  text: "Save"
                  bordered: true
                  foreground: root.contentForeground
                  fontFamily: root.contentFontFamily
                  fontSize: Style.font.bodySmall
                  anchors.right: parent.right
                  anchors.verticalCenter: parent.verticalCenter
                  onClicked: Qcy.QcyState.setDeviceName(nameInput.text)
                }
              }

              Row {
                spacing: Style.spacing.md

                Button {
                  text: Qcy.QcyState.findActive ? "Stop LED flash" : "Find buds (LED)"
                  bordered: true
                  selected: Qcy.QcyState.findActive
                  foreground: root.contentForeground
                  fontFamily: root.contentFontFamily
                  fontSize: Style.font.bodySmall
                  onClicked: Qcy.QcyState.setFind(!Qcy.QcyState.findActive)
                }

                Button {
                  text: "Refresh"
                  bordered: true
                  foreground: root.contentForeground
                  fontFamily: root.contentFontFamily
                  fontSize: Style.font.bodySmall
                  onClicked: Qcy.QcyState.refresh()
                }
              }
            }
          }

          Column {
            width: parent.width
            spacing: Style.space(6)

            PanelSectionHeader {
              width: parent.width
              text: "Bar"
              foreground: root.contentForeground
              fontFamily: root.contentFontFamily
            }

            SettingRow {
              label: "Battery percent"
              checked: root.showBattery
              onToggled: root.updateSetting("showBattery", !root.showBattery)
            }

            SettingRow {
              label: "Mode name"
              checked: root.showMode
              onToggled: root.updateSetting("showMode", !root.showMode)
            }
          }

          Text {
            visible: Qcy.QcyState.lastError !== ""
            width: parent.width
            wrapMode: Text.Wrap
            text: Qcy.QcyState.lastError
            color: root.dimForeground
            font.family: root.contentFontFamily
            font.pixelSize: Style.font.caption
          }
        }
      }
    }
  }
}
