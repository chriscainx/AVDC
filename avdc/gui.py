"""Modern, responsive, thread-safe PySide6 / PyQt5 desktop GUI for AVDC v4.0.

Replaces the legacy 2021 fixed-geometry Qt Designer UI with responsive layouts,
a clean dark theme, and full support for v4.0 settings (TLS backend, rate limits,
per-site cookies, and custom mirror domains).
"""

from __future__ import annotations

import sys
import time
from pathlib import Path
from typing import Any, Callable

try:
    from PySide6 import QtWidgets
    from PySide6.QtCore import Qt, QThread, Signal as pyqtSignal
    from PySide6.QtGui import QPixmap, QTextCursor
    from PySide6.QtWidgets import (
        QApplication,
        QCheckBox,
        QComboBox,
        QDoubleSpinBox,
        QFileDialog,
        QFormLayout,
        QGroupBox,
        QHBoxLayout,
        QLabel,
        QLineEdit,
        QListWidget,
        QMainWindow,
        QPlainTextEdit,
        QProgressBar,
        QPushButton,
        QScrollArea,
        QSpinBox,
        QSplitter,
        QStackedWidget,
        QTabWidget,
        QTreeWidget,
        QTreeWidgetItem,
        QVBoxLayout,
        QWidget,
    )
except ImportError:
    from PyQt5 import QtWidgets  # type: ignore[no-redef]
    from PyQt5.QtCore import Qt, QThread, pyqtSignal  # type: ignore[no-redef]
    from PyQt5.QtGui import QPixmap, QTextCursor  # type: ignore[no-redef]
    from PyQt5.QtWidgets import (  # type: ignore[no-redef]
        QApplication,
        QCheckBox,
        QComboBox,
        QDoubleSpinBox,
        QFileDialog,
        QFormLayout,
        QGroupBox,
        QHBoxLayout,
        QLabel,
        QLineEdit,
        QListWidget,
        QMainWindow,
        QPlainTextEdit,
        QProgressBar,
        QPushButton,
        QScrollArea,
        QSpinBox,
        QSplitter,
        QStackedWidget,
        QTabWidget,
        QTreeWidget,
        QTreeWidgetItem,
        QVBoxLayout,
        QWidget,
    )

from avdc import __version__
from avdc.emby import EmbyClient
from avdc.http_client import HttpClient
from avdc.image_ops import crop_poster_from_thumb, fix_poster_aspect
from avdc.models import AppConfig
from avdc.pipeline import ProcessResult, ScrapingPipeline

_WEBSITES = ("all", "javbus", "javdb", "dmm", "mgstage", "jav321", "avsox", "xcity")
_BACKENDS = ("auto", "httpx", "curl_cffi")
_PROXY_TYPES = ("no", "http", "socks5")
_MARK_POSITIONS = ("top_left", "top_right", "bottom_right", "bottom_left")

DARK_STYLESHEET = """
QMainWindow, QWidget {
    background-color: #0f172a;
    color: #e2e8f0;
    font-family: "Inter", "PingFang SC", "Microsoft YaHei", sans-serif;
    font-size: 13px;
}
QListWidget#sidebar {
    background-color: #111c33;
    border: none;
    border-right: 1px solid #1e293b;
    padding: 8px;
    outline: none;
}
QListWidget#sidebar::item {
    padding: 10px 14px;
    margin: 2px 0;
    border-radius: 8px;
    color: #94a3b8;
}
QListWidget#sidebar::item:selected {
    background-color: #2563eb;
    color: #ffffff;
    font-weight: 600;
}
QListWidget#sidebar::item:hover:!selected {
    background-color: #1e293b;
    color: #f8fafc;
}
QGroupBox {
    border: 1px solid #1e293b;
    border-radius: 10px;
    margin-top: 12px;
    padding: 12px;
    background-color: #131f38;
    font-weight: 600;
}
QGroupBox::title {
    subcontrol-origin: margin;
    left: 12px;
    padding: 0 6px;
    color: #93c5fd;
}
QLineEdit, QComboBox, QSpinBox, QDoubleSpinBox, QPlainTextEdit, QTreeWidget {
    background-color: #0b1222;
    border: 1px solid #334155;
    border-radius: 6px;
    padding: 6px 8px;
    color: #f1f5f9;
}
QLineEdit:focus, QComboBox:focus, QSpinBox:focus, QDoubleSpinBox:focus {
    border-color: #3b82f6;
}
QPushButton {
    background-color: #1e293b;
    border: 1px solid #334155;
    border-radius: 7px;
    padding: 7px 14px;
    color: #f8fafc;
    font-weight: 500;
}
QPushButton:hover {
    background-color: #334155;
}
QPushButton#primaryBtn {
    background-color: #2563eb;
    border-color: #3b82f6;
    color: #ffffff;
    font-weight: 600;
}
QPushButton#primaryBtn:hover {
    background-color: #1d4ed8;
}
QPushButton:disabled {
    background-color: #1e293b;
    color: #64748b;
}
QProgressBar {
    background-color: #1e293b;
    border: none;
    border-radius: 6px;
    height: 10px;
    text-align: center;
}
QProgressBar::chunk {
    background-color: #3b82f6;
    border-radius: 6px;
}
QTabWidget::pane {
    border: 1px solid #1e293b;
    border-radius: 8px;
    background-color: #131f38;
}
QTabBar::tab {
    background-color: #111c33;
    color: #94a3b8;
    padding: 8px 16px;
    border-top-left-radius: 6px;
    border-top-right-radius: 6px;
    margin-right: 4px;
}
QTabBar::tab:selected {
    background-color: #2563eb;
    color: #ffffff;
    font-weight: 600;
}
"""


class WorkerThread(QThread):
    """Background worker that communicates with the GUI strictly via Qt Signals."""

    log_signal = pyqtSignal(str)
    progress_signal = pyqtSignal(int)
    item_signal = pyqtSignal(object)
    done_signal = pyqtSignal()

    def __init__(self, task: Callable[[WorkerThread], None], parent: Any = None) -> None:
        super().__init__(parent)
        self._task = task

    def run(self) -> None:
        try:
            self._task(self)
        except Exception as exc:
            self.log_signal.emit(f"[-] Worker error: {exc}")
        finally:
            self.done_signal.emit()


class AvdcMainWindow(QMainWindow):
    """Modern responsive desktop GUI backed by avdc.pipeline and avdc.models."""

    def __init__(self, config_path: str = "config.ini", parent: Any = None) -> None:
        super().__init__(parent)
        self.config_path = Path(config_path)
        self.config = AppConfig.from_ini(self.config_path)
        self.results_by_key: dict[str, ProcessResult] = {}
        self._workers: list[WorkerThread] = []
        self._run_count = 0

        self.setWindowTitle(f"AVDC v{__version__} — Metadata Scraper & Organizer")
        self.resize(1120, 740)
        self.setStyleSheet(DARK_STYLESHEET)

        self._build_layout()
        self.load_config_to_ui()
        self._append_log(f"[*] AVDC v{__version__} ready (backend={self.config.http.backend})")

    # ------------------------------------------------------------------ Layout
    def _build_layout(self) -> None:
        central = QWidget()
        root_layout = QHBoxLayout(central)
        root_layout.setContentsMargins(0, 0, 0, 0)
        root_layout.setSpacing(0)

        # Sidebar
        self.sidebar = QListWidget()
        self.sidebar.setObjectName("sidebar")
        self.sidebar.setFixedWidth(180)
        self.sidebar.addItems(["刮削主页", "单文件与工具", "系统设置", "运行日志"])
        self.sidebar.setCurrentRow(0)
        self.sidebar.currentRowChanged.connect(self._on_nav_changed)
        root_layout.addWidget(self.sidebar)

        # Main stacked pages
        self.pages = QStackedWidget()
        self.pages.addWidget(self._build_scrape_page())
        self.pages.addWidget(self._build_tools_page())
        self.pages.addWidget(self._build_settings_page())
        self.pages.addWidget(self._build_log_page())
        root_layout.addWidget(self.pages, stretch=1)

        self.setCentralWidget(central)

    def _build_scrape_page(self) -> QWidget:
        page = QWidget()
        layout = QVBoxLayout(page)
        layout.setContentsMargins(16, 16, 16, 16)
        layout.setSpacing(12)

        # Top control bar
        bar = QHBoxLayout()
        self.edit_media_path_quick = QLineEdit()
        self.edit_media_path_quick.setPlaceholderText("选择待刮削的视频目录...")
        btn_browse = QPushButton("选择目录")
        btn_browse.clicked.connect(self._browse_media_dir)
        self.combo_site_quick = QComboBox()
        self.combo_site_quick.addItems(list(_WEBSITES))
        self.btn_start = QPushButton("开始刮削")
        self.btn_start.setObjectName("primaryBtn")
        self.btn_start.clicked.connect(self.start_batch_scrape)
        bar.addWidget(self.edit_media_path_quick, stretch=1)
        bar.addWidget(btn_browse)
        bar.addWidget(self.combo_site_quick)
        bar.addWidget(self.btn_start)
        layout.addLayout(bar)

        # Progress bar
        prog_row = QHBoxLayout()
        self.progress_bar = QProgressBar()
        self.progress_bar.setRange(0, 100)
        self.label_progress = QLabel("0%")
        prog_row.addWidget(self.progress_bar, stretch=1)
        prog_row.addWidget(self.label_progress)
        layout.addLayout(prog_row)

        # Splitter: Left tree | Right details
        splitter = QSplitter(Qt.Horizontal)

        self.tree_results = QTreeWidget()
        self.tree_results.setHeaderLabel("刮削结果")
        self.item_succ = QTreeWidgetItem(self.tree_results, ["成功"])
        self.item_fail = QTreeWidgetItem(self.tree_results, ["失败"])
        self.tree_results.expandAll()
        self.tree_results.itemClicked.connect(self._on_tree_clicked)
        splitter.addWidget(self.tree_results)

        detail_widget = QWidget()
        detail_layout = QVBoxLayout(detail_widget)
        detail_layout.setContentsMargins(8, 0, 0, 0)

        images_row = QHBoxLayout()
        self.label_poster = QLabel("封面 Poster")
        self.label_poster.setAlignment(Qt.AlignCenter)
        self.label_poster.setMinimumSize(180, 260)
        self.label_poster.setStyleSheet("border: 1px dashed #334155; border-radius: 8px;")
        self.label_thumb = QLabel("缩略图 Thumb")
        self.label_thumb.setAlignment(Qt.AlignCenter)
        self.label_thumb.setMinimumSize(320, 220)
        self.label_thumb.setStyleSheet("border: 1px dashed #334155; border-radius: 8px;")
        images_row.addWidget(self.label_poster, stretch=2)
        images_row.addWidget(self.label_thumb, stretch=3)
        detail_layout.addLayout(images_row)

        meta_group = QGroupBox("元数据详情")
        meta_form = QFormLayout(meta_group)
        self.meta_labels: dict[str, QLabel] = {}
        for field_key, label_text in (
            ("number", "番号"),
            ("title", "标题"),
            ("actors", "演员"),
            ("release", "发行日"),
            ("studio", "制作商"),
            ("tags", "标签"),
            ("source", "来源站"),
        ):
            lbl = QLabel("-")
            lbl.setWordWrap(True)
            self.meta_labels[field_key] = lbl
            meta_form.addRow(label_text, lbl)
        detail_layout.addWidget(meta_group, stretch=1)

        splitter.addWidget(detail_widget)
        splitter.setSizes([280, 620])
        layout.addWidget(splitter, stretch=1)

        return page

    def _build_tools_page(self) -> QWidget:
        page = QWidget()
        layout = QVBoxLayout(page)
        layout.setContentsMargins(16, 16, 16, 16)
        layout.setSpacing(14)

        # Single file scrape
        g_single = QGroupBox("单文件精准刮削")
        f_single = QFormLayout(g_single)
        file_row = QHBoxLayout()
        self.edit_single_file = QLineEdit()
        btn_pick = QPushButton("选择文件")
        btn_pick.clicked.connect(self._pick_single_file)
        file_row.addWidget(self.edit_single_file, stretch=1)
        file_row.addWidget(btn_pick)
        self.edit_single_number = QLineEdit()
        self.edit_single_number.setPlaceholderText("留空则自动从文件名提取")
        self.edit_single_url = QLineEdit()
        self.edit_single_url.setPlaceholderText("可选：直接指定详情页 URL")
        self.combo_single_site = QComboBox()
        self.combo_single_site.addItems(list(_WEBSITES))
        btn_run_single = QPushButton("开始单文件刮削")
        btn_run_single.setObjectName("primaryBtn")
        btn_run_single.clicked.connect(self.start_single_scrape)
        f_single.addRow("视频文件", file_row)
        f_single.addRow("指定番号", self.edit_single_number)
        f_single.addRow("指定网址", self.edit_single_url)
        f_single.addRow("目标站点", self.combo_single_site)
        f_single.addRow("", btn_run_single)
        layout.addWidget(g_single)

        # Local geometric crop & movie flatten
        g_local = QGroupBox("本地媒体工具（离线纯 Pillow，无云端 API）")
        row_local = QHBoxLayout(g_local)
        btn_crop = QPushButton("几何裁剪缩略图为 Poster")
        btn_crop.clicked.connect(self.crop_selected_thumb)
        btn_flatten = QPushButton("归集子目录视频到 Movie_moved")
        btn_flatten.clicked.connect(self.start_flatten_movies)
        row_local.addWidget(btn_crop)
        row_local.addWidget(btn_flatten)
        layout.addWidget(g_local)

        # Emby/Jellyfin avatar sync
        g_emby = QGroupBox("Emby / Jellyfin 演员头像同步")
        row_emby = QHBoxLayout(g_emby)
        btn_emby_dry = QPushButton("预览可匹配头像 (Dry-Run)")
        btn_emby_dry.clicked.connect(lambda: self.start_emby_sync(dry_run=True))
        btn_emby_up = QPushButton("批量上传演员头像")
        btn_emby_up.setObjectName("primaryBtn")
        btn_emby_up.clicked.connect(lambda: self.start_emby_sync(dry_run=False))
        row_emby.addWidget(btn_emby_dry)
        row_emby.addWidget(btn_emby_up)
        layout.addWidget(g_emby)

        layout.addStretch(1)
        return page

    def _build_settings_page(self) -> QWidget:
        page = QWidget()
        outer = QVBoxLayout(page)
        outer.setContentsMargins(16, 16, 16, 16)

        tabs = QTabWidget()

        # Tab 1: General & Naming
        t_gen = QWidget()
        f_gen = QFormLayout(t_gen)
        self.combo_mode = QComboBox()
        self.combo_mode.addItems(["1 - 刮削并整理", "2 - 仅整理文件"])
        self.chk_soft_link = QCheckBox("使用软链接代替移动文件")
        self.chk_fail_move = QCheckBox("刮削失败时移动到 failed 目录")
        self.edit_success_dir = QLineEdit()
        self.edit_fail_dir = QLineEdit()
        self.edit_folder_rule = QLineEdit()
        self.edit_media_rule = QLineEdit()
        self.edit_file_rule = QLineEdit()
        self.combo_mark_pos = QComboBox()
        self.combo_mark_pos.addItems(list(_MARK_POSITIONS))
        self.chk_poster_mark = QCheckBox("Poster 添加角标水印")
        self.chk_thumb_mark = QCheckBox("Thumb 添加角标水印")
        f_gen.addRow("运行模式", self.combo_mode)
        f_gen.addRow("成功输出目录", self.edit_success_dir)
        f_gen.addRow("失败输出目录", self.edit_fail_dir)
        f_gen.addRow("目录命名规则", self.edit_folder_rule)
        f_gen.addRow("媒体库标题规则", self.edit_media_rule)
        f_gen.addRow("本地文件命名", self.edit_file_rule)
        f_gen.addRow("水印位置", self.combo_mark_pos)
        f_gen.addRow("", self.chk_poster_mark)
        f_gen.addRow("", self.chk_thumb_mark)
        f_gen.addRow("", self.chk_soft_link)
        f_gen.addRow("", self.chk_fail_move)
        tabs.addTab(self._wrap_scroll(t_gen), "基础与命名")

        # Tab 2: Network, TLS Backend & Rate Limits
        t_net = QWidget()
        f_net = QFormLayout(t_net)
        self.combo_proxy_type = QComboBox()
        self.combo_proxy_type.addItems(list(_PROXY_TYPES))
        self.edit_proxy_addr = QLineEdit()
        self.edit_proxy_addr.setPlaceholderText("127.0.0.1:7890")
        self.spin_timeout = QSpinBox()
        self.spin_timeout.setRange(1, 120)
        self.spin_retry = QSpinBox()
        self.spin_retry.setRange(1, 10)
        self.combo_backend = QComboBox()
        self.combo_backend.addItems(list(_BACKENDS))
        self.edit_impersonate = QLineEdit()
        self.edit_impersonate.setPlaceholderText("chrome124")
        f_net.addRow("代理类型", self.combo_proxy_type)
        f_net.addRow("代理地址", self.edit_proxy_addr)
        f_net.addRow("超时 (秒)", self.spin_timeout)
        f_net.addRow("重试次数", self.spin_retry)
        f_net.addRow("HTTP/TLS 后端", self.combo_backend)
        f_net.addRow("TLS 指纹 (curl_cffi)", self.edit_impersonate)

        self.rate_spins: dict[str, QDoubleSpinBox] = {}
        for site in ("default", "javdb", "javbus", "jav321", "dmm", "mgstage", "avsox", "xcity"):
            sp = QDoubleSpinBox()
            sp.setRange(0.0, 60.0)
            sp.setSingleStep(0.5)
            sp.setSuffix(" s")
            self.rate_spins[site] = sp
            f_net.addRow(f"限流间隔 ({site})", sp)
        tabs.addTab(self._wrap_scroll(t_net), "网络 / TLS / 限流")

        # Tab 3: Per-site Cookies & Mirror Domains
        t_sites = QWidget()
        f_sites = QFormLayout(t_sites)
        self.cookie_edits: dict[str, QLineEdit] = {}
        for site in ("javbus", "javdb", "dmm", "mgstage", "jav321", "avsox", "xcity"):
            ed = QLineEdit()
            ed.setPlaceholderText("k1=v1; k2=v2")
            self.cookie_edits[site] = ed
            f_sites.addRow(f"Cookie ({site})", ed)

        self.domain_edits: dict[str, QLineEdit] = {}
        for key in ("javbus", "javbus_us", "javdb", "jav321", "avsox", "mgstage", "dmm", "xcity"):
            ed = QLineEdit()
            self.domain_edits[key] = ed
            f_sites.addRow(f"镜像域名 ({key})", ed)
        tabs.addTab(self._wrap_scroll(t_sites), "分站 Cookie 与域名")

        # Tab 4: Emby / Jellyfin
        t_emby = QWidget()
        f_emby = QFormLayout(t_emby)
        self.edit_emby_url = QLineEdit()
        self.edit_emby_key = QLineEdit()
        self.edit_emby_key.setEchoMode(QLineEdit.Password)
        f_emby.addRow("Emby/Jellyfin 地址", self.edit_emby_url)
        f_emby.addRow("API Key", self.edit_emby_key)
        tabs.addTab(t_emby, "Emby / Jellyfin")

        outer.addWidget(tabs, stretch=1)

        btn_row = QHBoxLayout()
        btn_reset = QPushButton("恢复默认配置")
        btn_reset.clicked.connect(self.reset_default_config)
        btn_save = QPushButton("保存配置到 config.ini")
        btn_save.setObjectName("primaryBtn")
        btn_save.clicked.connect(self.save_config_from_ui)
        btn_row.addStretch(1)
        btn_row.addWidget(btn_reset)
        btn_row.addWidget(btn_save)
        outer.addLayout(btn_row)
        return page

    def _build_log_page(self) -> QWidget:
        page = QWidget()
        layout = QVBoxLayout(page)
        layout.setContentsMargins(16, 16, 16, 16)
        self.log_view = QPlainTextEdit()
        self.log_view.setReadOnly(True)
        btn_clear = QPushButton("清空日志")
        btn_clear.clicked.connect(self.log_view.clear)
        layout.addWidget(self.log_view, stretch=1)
        layout.addWidget(btn_clear, alignment=Qt.AlignRight)
        return page

    @staticmethod
    def _wrap_scroll(widget: QWidget) -> QScrollArea:
        area = QScrollArea()
        area.setWidgetResizable(True)
        area.setFrameShape(QScrollArea.NoFrame)
        area.setWidget(widget)
        return area

    # ------------------------------------------------------------------ Config Sync
    def load_config_to_ui(self) -> None:
        c = self.config
        self.edit_media_path_quick.setText(c.media.media_path)
        if c.common.website in _WEBSITES:
            self.combo_site_quick.setCurrentIndex(_WEBSITES.index(c.common.website))
        self.combo_mode.setCurrentIndex(0 if c.common.main_mode == 1 else 1)
        self.chk_soft_link.setChecked(c.common.soft_link)
        self.chk_fail_move.setChecked(c.common.failed_file_move)
        self.edit_success_dir.setText(c.common.success_output_folder)
        self.edit_fail_dir.setText(c.common.failed_output_folder)
        self.edit_folder_rule.setText(c.name_rule.folder_name)
        self.edit_media_rule.setText(c.name_rule.naming_media)
        self.edit_file_rule.setText(c.name_rule.naming_file)
        if c.mark.mark_pos in _MARK_POSITIONS:
            self.combo_mark_pos.setCurrentIndex(_MARK_POSITIONS.index(c.mark.mark_pos))
        self.chk_poster_mark.setChecked(c.mark.poster_mark)
        self.chk_thumb_mark.setChecked(c.mark.thumb_mark)

        self.combo_proxy_type.setCurrentIndex(_PROXY_TYPES.index(c.proxy.type))
        self.edit_proxy_addr.setText(c.proxy.proxy)
        self.spin_timeout.setValue(c.proxy.timeout)
        self.spin_retry.setValue(c.proxy.retry)
        self.combo_backend.setCurrentIndex(_BACKENDS.index(c.http.backend))
        self.edit_impersonate.setText(c.http.impersonate)

        for site, sp in self.rate_spins.items():
            sp.setValue(float(getattr(c.rate_limit, site, 0.5)))
        for site, ed in self.cookie_edits.items():
            ed.setText(str(getattr(c.cookies, site, "")))
        for key, ed in self.domain_edits.items():
            ed.setText(str(getattr(c.domains, key, "")))

        self.edit_emby_url.setText(c.emby.emby_url)
        self.edit_emby_key.setText(c.emby.api_key)

    def save_config_from_ui(self) -> None:
        c = self.config
        c.media.media_path = self.edit_media_path_quick.text().strip()
        c.common.website = self.combo_site_quick.currentText()
        c.common.main_mode = 1 if self.combo_mode.currentIndex() == 0 else 2
        c.common.soft_link = self.chk_soft_link.isChecked()
        c.common.failed_file_move = self.chk_fail_move.isChecked()
        c.common.success_output_folder = self.edit_success_dir.text().strip() or "JAV_output"
        c.common.failed_output_folder = self.edit_fail_dir.text().strip() or "failed"
        c.name_rule.folder_name = self.edit_folder_rule.text().strip()
        c.name_rule.naming_media = self.edit_media_rule.text().strip()
        c.name_rule.naming_file = self.edit_file_rule.text().strip()
        c.mark.mark_pos = self.combo_mark_pos.currentText()  # type: ignore[assignment]
        c.mark.poster_mark = self.chk_poster_mark.isChecked()
        c.mark.thumb_mark = self.chk_thumb_mark.isChecked()

        c.proxy.type = self.combo_proxy_type.currentText()  # type: ignore[assignment]
        c.proxy.proxy = self.edit_proxy_addr.text().strip()
        c.proxy.timeout = self.spin_timeout.value()
        c.proxy.retry = self.spin_retry.value()
        c.http.backend = self.combo_backend.currentText()  # type: ignore[assignment]
        c.http.impersonate = self.edit_impersonate.text().strip() or "chrome124"

        for site, sp in self.rate_spins.items():
            setattr(c.rate_limit, site, sp.value())
        for site, ed in self.cookie_edits.items():
            setattr(c.cookies, site, ed.text().strip())
        for key, ed in self.domain_edits.items():
            setattr(c.domains, key, ed.text().strip())

        c.emby.emby_url = self.edit_emby_url.text().strip()
        c.emby.api_key = self.edit_emby_key.text().strip()
        c.to_ini(self.config_path)
        self._append_log(f"[+] Config saved to {self.config_path}")

    def reset_default_config(self) -> None:
        self.config = AppConfig()
        self.config.to_ini(self.config_path)
        self.load_config_to_ui()
        self._append_log("[+] Config reset to defaults")

    # ------------------------------------------------------------------ Slots & Workers
    def _on_nav_changed(self, idx: int) -> None:
        if 0 <= idx < self.pages.count():
            self.pages.setCurrentIndex(idx)

    def _browse_media_dir(self) -> None:
        folder = QFileDialog.getExistingDirectory(self, "选择视频目录", self.edit_media_path_quick.text())
        if folder:
            self.edit_media_path_quick.setText(folder)

    def _pick_single_file(self) -> None:
        filepath, _ = QFileDialog.getOpenFileName(
            self, "选择视频文件", self.edit_media_path_quick.text(), "All Files(*)"
        )
        if filepath:
            self.edit_single_file.setText(filepath)

    def _append_log(self, text: str) -> None:
        self.log_view.appendPlainText(text)
        self.log_view.moveCursor(QTextCursor.End)
        if self.config.save_log:
            Path("Log").mkdir(exist_ok=True)
            with open(Path("Log") / f"{time.strftime('%Y-%m-%d')}.txt", "a", encoding="utf-8") as f:
                f.write(text + "\n")

    def _set_progress(self, percent: int) -> None:
        self.progress_bar.setValue(percent)
        self.label_progress.setText(f"{percent}%")

    def _on_item_done(self, res: ProcessResult) -> None:
        key = f"{self._run_count}-{len(self.results_by_key) + 1}"
        self.results_by_key[key] = res
        parent = self.item_succ if res.status == "success" else self.item_fail
        node = QTreeWidgetItem(parent, [f"{key}.{res.number or res.filepath.stem}"])
        parent.addChild(node)
        if res.status == "success":
            self._display_result(res)

    def _on_tree_clicked(self, item: QTreeWidgetItem, _col: int) -> None:
        key = item.text(0).split(".")[0]
        if key in self.results_by_key:
            self._display_result(self.results_by_key[key])

    def _display_result(self, res: ProcessResult) -> None:
        if not res.metadata:
            return
        m = res.metadata
        self.meta_labels["number"].setText(m.number or "-")
        self.meta_labels["title"].setText(m.title or "-")
        self.meta_labels["actors"].setText(m.actor_display)
        self.meta_labels["release"].setText(m.release or "-")
        self.meta_labels["studio"].setText(m.studio or "-")
        self.meta_labels["tags"].setText(", ".join(m.tags) or "-")
        self.meta_labels["source"].setText(m.source or "-")
        if res.poster_path and res.poster_path.exists():
            self.label_poster.setPixmap(
                QPixmap(str(res.poster_path)).scaled(
                    self.label_poster.size(), Qt.KeepAspectRatio, Qt.SmoothTransformation
                )
            )
        if res.thumb_path and res.thumb_path.exists():
            self.label_thumb.setPixmap(
                QPixmap(str(res.thumb_path)).scaled(
                    self.label_thumb.size(), Qt.KeepAspectRatio, Qt.SmoothTransformation
                )
            )

    def _spawn_worker(
        self, task: Callable[[WorkerThread], None], on_done: Callable[[], None] | None = None
    ) -> None:
        worker = WorkerThread(task, parent=self)
        worker.log_signal.connect(self._append_log)
        worker.progress_signal.connect(self._set_progress)
        worker.item_signal.connect(self._on_item_done)
        if on_done:
            worker.done_signal.connect(on_done)
        worker.done_signal.connect(lambda: self._workers.remove(worker) if worker in self._workers else None)
        self._workers.append(worker)
        worker.start()

    # ------------------------------------------------------------------ Actions
    def start_batch_scrape(self) -> None:
        self.save_config_from_ui()
        self._run_count += 1
        self.btn_start.setEnabled(False)
        self._set_progress(0)

        def _task(w: WorkerThread) -> None:
            with ScrapingPipeline(
                self.config,
                on_log=w.log_signal.emit,
                on_progress=lambda cur, tot: w.progress_signal.emit(int(cur * 100 / max(1, tot))),
                on_item_done=w.item_signal.emit,
            ) as pipeline:
                pipeline.process_directory()

        self._spawn_worker(_task, on_done=lambda: self.btn_start.setEnabled(True))

    def start_single_scrape(self) -> None:
        filepath = self.edit_single_file.text().strip()
        if not filepath:
            return
        self.save_config_from_ui()
        self.sidebar.setCurrentRow(0)
        site = self.combo_single_site.currentText()
        appoint_number = self.edit_single_number.text().strip()
        appoint_url = self.edit_single_url.text().strip()

        def _task(w: WorkerThread) -> None:
            with ScrapingPipeline(
                self.config,
                on_log=w.log_signal.emit,
                on_item_done=w.item_signal.emit,
            ) as pipeline:
                pipeline.process_file(
                    filepath,
                    website=site,
                    appoint_number=appoint_number,
                    appoint_url=appoint_url,
                )

        self._spawn_worker(_task)

    def crop_selected_thumb(self) -> None:
        filepath, _ = QFileDialog.getOpenFileName(
            self, "选择缩略图", self.edit_media_path_quick.text(), "Images (*.jpg *.png);;All Files(*)"
        )
        if not filepath:
            return
        src = Path(filepath)
        dst = src.with_name(
            src.name.replace("-thumb", "-poster") if "-thumb" in src.name else f"{src.stem}-poster.jpg"
        )
        crop_poster_from_thumb(src, dst, mode=0)
        fix_poster_aspect(dst)
        self._append_log(f"[+] Poster cropped (local geometric crop): {dst}")

    def start_flatten_movies(self) -> None:
        self.save_config_from_ui()
        self.sidebar.setCurrentRow(3)

        def _task(w: WorkerThread) -> None:
            with ScrapingPipeline(self.config, on_log=w.log_signal.emit) as pipeline:
                moved = pipeline.flatten_movies()
                w.log_signal.emit(f"[+] Moved {len(moved)} movies into Movie_moved")

        self._spawn_worker(_task)

    def start_emby_sync(self, *, dry_run: bool) -> None:
        self.save_config_from_ui()
        self.sidebar.setCurrentRow(3)

        def _task(w: WorkerThread) -> None:
            with HttpClient.from_config(self.config) as http:
                emby = EmbyClient(self.config.emby, http)
                matched = emby.sync_actor_folder("Actor", dry_run=dry_run)
                verb = "Matched" if dry_run else "Uploaded"
                for name, pic in matched:
                    w.log_signal.emit(f"[+] {verb}: {name} <- {pic.name}")
                w.log_signal.emit(f"[+] Emby sync total: {len(matched)}")

        self._spawn_worker(_task)


def run_gui(config_path: str = "config.ini") -> int:
    app = QApplication(sys.argv)
    win = AvdcMainWindow(config_path=config_path)
    win.show()
    return int(app.exec())
