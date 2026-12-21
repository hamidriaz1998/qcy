import QtQuick
import Quickshell.Io
import qs.Commons
import qs.Ui
import "." as Qcy

BarWidget {
  id: root
  moduleName: "hamid.qcy"

  readonly property bool showBattery: setting("showBattery", true) === true
  readonly property bool showMode: setting("showMode", false) === true
  readonly property string fontFamily: bar ? bar.fontFamily : Style.font.family
  readonly property color barForeground: bar ? bar.barForeground : Color.foreground
  readonly property bool present: Qcy.QcyState.connected
  readonly property bool showsPercent: showBattery && Qcy.QcyState.lowestBattery >= 0 && !button.vertical
  readonly property bool showsMode: showMode && Qcy.QcyState.shownMode !== "" && !button.vertical

  readonly property bool opened: panelLoader.item ? panelLoader.item.opened === true : false
  readonly property bool popoutSwitchClosing: panelLoader.item
    ? panelLoader.item.popoutSwitchClosing === true
    : false

  function injectPanel() {
    var target = panelLoader.item
    if (!target) return
    if ("bar" in target) target.bar = root.bar
    if ("settings" in target) target.settings = root.settings
    if ("anchorItem" in target) target.anchorItem = button
    if ("hostWidget" in target) target.hostWidget = root
  }

  function open() { if (panelLoader.item) panelLoader.item.open() }
  function close() { if (panelLoader.item) panelLoader.item.close() }
  function toggle() { if (panelLoader.item) panelLoader.item.toggle() }
  function closeForPopoutSwitch() { if (panelLoader.item) panelLoader.item.closeForPopoutSwitch() }

  function tooltip() {
    var state = Qcy.QcyState
    var name = state.deviceName || "QCY"
    if (!state.control) return name + " · connecting…"
    return name + " · " + state.modeLabel(state.shownMode) + " · right-click to switch"
  }

  visible: true
  implicitWidth: present ? button.implicitWidth : 0
  implicitHeight: present ? button.implicitHeight : 0
  opacity: present ? 1 : 0

  onBarChanged: injectPanel()
  onSettingsChanged: injectPanel()

  Loader {
    id: panelLoader
    active: true
    source: Qt.resolvedUrl("Panel.qml")
    visible: false
    onLoaded: {
      root.injectPanel()
      Qt.callLater(root.injectPanel)
    }
  }

  IpcHandler {
    target: "hamid.qcy"
    function open(): void { root.open() }
    function close(): void { root.close() }
    function show(): void { root.open() }
    function hide(): void { root.close() }
    function toggle(): void { root.toggle() }
    function cycle(): void { Qcy.QcyState.cycleMode() }
    function mode(value: string): void { Qcy.QcyState.setMode(value) }
  }

  WidgetButton {
    id: button
    anchors.fill: parent
    bar: root.bar
    labelVisible: false
    hasVisualContent: true
    keepSpace: root.present
    dimmed: !Qcy.QcyState.control
    fixedWidth: vertical ? -1 : barContent.implicitWidth + scaledHorizontalMargin * 2
    fixedHeight: vertical ? Style.bar.iconSlot : -1
    tooltipText: root.tooltip()
    onPressed: function(buttonCode) {
      if (buttonCode === Qt.LeftButton) root.toggle()
      else if (buttonCode === Qt.RightButton) Qcy.QcyState.cycleMode()
    }

    Row {
      id: barContent
      anchors.centerIn: parent
      spacing: Style.space(5)

      Text {
        text: Qcy.QcyState.modeGlyph(Qcy.QcyState.shownMode)
        color: root.barForeground
        font.family: root.fontFamily
        font.pixelSize: Style.bar.iconFont
        renderType: Text.NativeRendering
        anchors.verticalCenter: parent.verticalCenter
      }

      Text {
        visible: root.showsMode
        text: Qcy.QcyState.modeLabel(Qcy.QcyState.shownMode)
        color: root.barForeground
        font.family: root.fontFamily
        font.pixelSize: Style.bar.iconFont
        renderType: Text.NativeRendering
        anchors.verticalCenter: parent.verticalCenter
      }

      Text {
        visible: root.showsPercent
        text: Qcy.QcyState.lowestBattery + "%"
        color: root.barForeground
        font.family: root.fontFamily
        font.pixelSize: Style.bar.iconFont
        renderType: Text.NativeRendering
        anchors.verticalCenter: parent.verticalCenter
      }
    }
  }
}
