#!/usr/bin/env python3
"""Thread-safe PyQt5 / PySide6 GUI wrapper delegating all work to avdc.pipeline.

All Baidu AI / face-detection code and unsafe cross-thread widget mutations have been removed.
"""

from __future__ import annotations

import sys
import time
from pathlib import Path
from typing import Any, Callable

try:
    from PySide6 import QtWidgets
    from PySide6.QtCore import Qt, QThread, Signal as pyqtSignal
    from PySide6.QtGui import QCursor, QPixmap, QTextCursor
    from PySide6.QtWidgets import QApplication, QMainWindow, QTreeWidgetItem
except ImportError:
    from PyQt5 import QtWidgets  # type: ignore[no-redef]
    from PyQt5.QtCore import Qt, QThread, pyqtSignal  # type: ignore[no-redef]
    from PyQt5.QtGui import QCursor, QPixmap, QTextCursor  # type: ignore[no-redef]
    from PyQt5.QtWidgets import QApplication, QMainWindow, QTreeWidgetItem  # type: ignore[no-redef]

from Ui.AVDC import Ui_AVDV
from avdc import __version__
from avdc.emby import EmbyClient
from avdc.http_client import HttpClient
from avdc.image_ops import crop_poster_from_thumb, fix_poster_aspect
from avdc.models import AppConfig
from avdc.pipeline import ProcessResult, ScrapingPipeline

_WEBSITES = ("all", "mgstage", "javbus", "jav321", "javdb", "avsox", "xcity", "dmm")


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


class AvdcMainWindow(QMainWindow, Ui_AVDV):
    """Thin, thread-safe desktop GUI shell backed by avdc.pipeline."""

    def __init__(self, config_path: str = "config.ini", parent: Any = None) -> None:
        super().__init__(parent)
        self.config_path = Path(config_path)
        self.config = AppConfig.from_ini(self.config_path)
        self.Ui = Ui_AVDV()
        self.Ui.setupUi(self)

        self.version = __version__
        self.count_claw = 0
        self.select_file_path = ""
        self.results_by_key: dict[str, ProcessResult] = {}
        self._workers: list[WorkerThread] = []
        self._drag = False
        self._drag_pos = None

        self.item_succ = self.Ui.treeWidget_number.topLevelItem(0)
        self.item_fail = self.Ui.treeWidget_number.topLevelItem(1)

        self._init_ui()
        self._connect_signals()
        self.load_config_to_ui()
        self._append_log(f"[*] AVDC v{self.version} ready (Baidu API removed, thread-safe Qt worker enabled)")

    def _init_ui(self) -> None:
        for candidate in ("AVDC-ico.png", "Img/AVDC-ico.png"):
            if Path(candidate).exists():
                self.Ui.label_ico.setScaledContents(True)
                self.Ui.label_ico.setPixmap(QPixmap(candidate))
                break
        self.Ui.progressBar_avdc.setValue(0)
        self.Ui.progressBar_avdc.setTextVisible(False)
        self.setWindowFlag(Qt.FramelessWindowHint)
        self.setAttribute(Qt.WA_TranslucentBackground)
        self.Ui.treeWidget_number.expandAll()

    def _connect_signals(self) -> None:
        self.Ui.stackedWidget.setCurrentIndex(0)
        self.Ui.pushButton_close.clicked.connect(self.close)
        self.Ui.pushButton_min.clicked.connect(self.showMinimized)
        self.Ui.pushButton_main.clicked.connect(lambda: self.Ui.stackedWidget.setCurrentIndex(0))
        self.Ui.pushButton_tool.clicked.connect(lambda: self.Ui.stackedWidget.setCurrentIndex(1))
        self.Ui.pushButton_setting.clicked.connect(lambda: self.Ui.stackedWidget.setCurrentIndex(2))
        self.Ui.pushButton_about.clicked.connect(lambda: self.Ui.stackedWidget.setCurrentIndex(3))
        self.Ui.pushButton_log.clicked.connect(lambda: self.Ui.stackedWidget.setCurrentIndex(4))

        self.Ui.pushButton_start_cap.clicked.connect(self.start_batch_scrape)
        self.Ui.pushButton_save_config.clicked.connect(self.save_config_from_ui)
        self.Ui.pushButton_init_config.clicked.connect(self.reset_default_config)
        self.Ui.pushButton_select_file.clicked.connect(self.select_single_file)
        self.Ui.pushButton_start_single_file.clicked.connect(self.start_single_scrape)
        self.Ui.pushButton_select_thumb.clicked.connect(self.crop_selected_thumb)
        self.Ui.pushButton_move_mp4.clicked.connect(self.start_flatten_movies)
        self.Ui.pushButton_add_actor_pic.clicked.connect(lambda: self.start_emby_sync(dry_run=False))
        self.Ui.pushButton_show_pic_actor.clicked.connect(lambda: self.start_emby_sync(dry_run=True))
        self.Ui.treeWidget_number.clicked.connect(self._on_tree_clicked)

    # ------------------------------------------------------------------ Window drag
    def mousePressEvent(self, event: Any) -> None:
        if event.button() == Qt.LeftButton:
            self._drag = True
            self._drag_pos = event.globalPos() - self.pos()
            self.setCursor(QCursor(Qt.OpenHandCursor))

    def mouseReleaseEvent(self, event: Any) -> None:
        if event.button() == Qt.LeftButton:
            self._drag = False
            self.setCursor(QCursor(Qt.ArrowCursor))

    def mouseMoveEvent(self, event: Any) -> None:
        if self._drag and self._drag_pos is not None:
            self.move(event.globalPos() - self._drag_pos)
            event.accept()

    # ------------------------------------------------------------------ Thread-safe UI slots
    def _append_log(self, text: str) -> None:
        self.Ui.textBrowser_log_main.append(text)
        self.Ui.textBrowser_log_main.moveCursor(QTextCursor.End)
        if self.config.save_log:
            Path("Log").mkdir(exist_ok=True)
            log_file = Path("Log") / f"{time.strftime('%Y-%m-%d')}.txt"
            with open(log_file, "a", encoding="utf-8") as f:
                f.write(text + "\n")

    def _set_progress(self, percent: int) -> None:
        self.Ui.progressBar_avdc.setValue(percent)
        self.Ui.label_percent.setText(f"{percent}%")

    def _on_item_done(self, res: ProcessResult) -> None:
        key = f"{self.count_claw}-{len(self.results_by_key) + 1}"
        self.results_by_key[key] = res
        parent = self.item_succ if res.status == "success" else self.item_fail
        node = QTreeWidgetItem(parent)
        node.setText(0, f"{key}.{res.number or res.filepath.stem}")
        parent.addChild(node)
        if res.status == "success":
            self._display_result(res)

    def _on_tree_clicked(self, _index: Any) -> None:
        item = self.Ui.treeWidget_number.currentItem()
        if not item:
            return
        key = item.text(0).split(".")[0]
        if key in self.results_by_key:
            self._display_result(self.results_by_key[key])

    def _display_result(self, res: ProcessResult) -> None:
        if not res.metadata:
            return
        m = res.metadata
        self.Ui.label_number.setText(m.number)
        self.Ui.label_release.setText(m.release)
        self.Ui.label_director.setText(m.director)
        self.Ui.label_label.setText(m.series)
        self.Ui.label_studio.setText(m.studio)
        self.Ui.label_publish.setText(m.publisher)
        self.Ui.label_title.setText(m.title)
        self.Ui.label_actor.setText(m.actor_display)
        self.Ui.label_outline.setText(m.outline)
        self.Ui.label_tag.setText(", ".join(m.tags))
        if self.Ui.checkBox_cover.isChecked():
            if res.poster_path and res.poster_path.exists():
                self.Ui.label_poster.setScaledContents(True)
                self.Ui.label_poster.setPixmap(QPixmap(str(res.poster_path)))
            if res.thumb_path and res.thumb_path.exists():
                self.Ui.label_thumb.setScaledContents(True)
                self.Ui.label_thumb.setPixmap(QPixmap(str(res.thumb_path)))

    def _spawn_worker(self, task: Callable[[WorkerThread], None], on_done: Callable[[], None] | None = None) -> None:
        worker = WorkerThread(task, parent=self)
        worker.log_signal.connect(self._append_log)
        worker.progress_signal.connect(self._set_progress)
        worker.item_signal.connect(self._on_item_done)
        if on_done:
            worker.done_signal.connect(on_done)
        worker.done_signal.connect(lambda: self._workers.remove(worker) if worker in self._workers else None)
        self._workers.append(worker)
        worker.start()

    # ------------------------------------------------------------------ Config sync
    def load_config_to_ui(self) -> None:
        c = self.config
        self.Ui.radioButton_common.setChecked(c.common.main_mode == 1)
        self.Ui.radioButton_sort.setChecked(c.common.main_mode == 2)
        self.Ui.radioButton_soft_on.setChecked(c.common.soft_link)
        self.Ui.radioButton_soft_off.setChecked(not c.common.soft_link)
        self.Ui.radioButton_fail_move_on.setChecked(c.common.failed_file_move)
        self.Ui.radioButton_fail_move_off.setChecked(not c.common.failed_file_move)
        self.Ui.checkBox_cover.setChecked(c.common.show_poster)
        if c.common.website in _WEBSITES:
            self.Ui.comboBox_website_all.setCurrentIndex(_WEBSITES.index(c.common.website))
        self.Ui.lineEdit_success.setText(c.common.success_output_folder)
        self.Ui.lineEdit_fail.setText(c.common.failed_output_folder)
        self.Ui.lineEdit_proxy.setText(c.proxy.proxy)
        self.Ui.horizontalSlider_timeout.setValue(c.proxy.timeout)
        self.Ui.horizontalSlider_retry.setValue(c.proxy.retry)
        self.Ui.lineEdit_movie_path.setText(c.media.media_path)
        self.Ui.lineEdit_emby_url.setText(c.emby.emby_url)
        self.Ui.lineEdit_api_key.setText(c.emby.api_key)

    def save_config_from_ui(self) -> None:
        c = self.config
        c.common.main_mode = 1 if self.Ui.radioButton_common.isChecked() else 2
        c.common.soft_link = self.Ui.radioButton_soft_on.isChecked()
        c.common.failed_file_move = self.Ui.radioButton_fail_move_on.isChecked()
        c.common.show_poster = self.Ui.checkBox_cover.isChecked()
        idx = self.Ui.comboBox_website_all.currentIndex()
        c.common.website = _WEBSITES[idx] if 0 <= idx < len(_WEBSITES) else "all"
        c.common.success_output_folder = self.Ui.lineEdit_success.text()
        c.common.failed_output_folder = self.Ui.lineEdit_fail.text()
        c.proxy.proxy = self.Ui.lineEdit_proxy.text()
        c.proxy.timeout = self.Ui.horizontalSlider_timeout.value()
        c.proxy.retry = self.Ui.horizontalSlider_retry.value()
        c.media.media_path = self.Ui.lineEdit_movie_path.text()
        c.emby.emby_url = self.Ui.lineEdit_emby_url.text()
        c.emby.api_key = self.Ui.lineEdit_api_key.text()
        c.to_ini(self.config_path)
        self._append_log(f"[+] Config saved to {self.config_path}")

    def reset_default_config(self) -> None:
        self.config = AppConfig()
        self.config.to_ini(self.config_path)
        self.load_config_to_ui()
        self._append_log("[+] Config reset to defaults")

    # ------------------------------------------------------------------ Actions
    def start_batch_scrape(self) -> None:
        self.save_config_from_ui()
        self.count_claw += 1
        self.Ui.pushButton_start_cap.setEnabled(False)
        self._set_progress(0)

        def _task(w: WorkerThread) -> None:
            with ScrapingPipeline(
                self.config,
                on_log=w.log_signal.emit,
                on_progress=lambda cur, tot: w.progress_signal.emit(int(cur * 100 / max(1, tot))),
                on_item_done=w.item_signal.emit,
            ) as pipeline:
                pipeline.process_directory()

        self._spawn_worker(_task, on_done=lambda: self.Ui.pushButton_start_cap.setEnabled(True))

    def select_single_file(self) -> None:
        filepath, _ = QtWidgets.QFileDialog.getOpenFileName(
            self, "选取视频文件", self.Ui.lineEdit_movie_path.text(), "All Files(*)"
        )
        if filepath:
            self.select_file_path = filepath

    def start_single_scrape(self) -> None:
        if not self.select_file_path:
            return
        self.save_config_from_ui()
        self.Ui.stackedWidget.setCurrentIndex(0)
        idx = self.Ui.comboBox_website.currentIndex()
        site = _WEBSITES[idx] if 0 <= idx < len(_WEBSITES) else "all"
        appoint_url = self.Ui.lineEdit_appoint_url.text().strip()
        appoint_number = self.Ui.lineEdit_movie_number.text().strip()

        def _task(w: WorkerThread) -> None:
            with ScrapingPipeline(
                self.config,
                on_log=w.log_signal.emit,
                on_item_done=w.item_signal.emit,
            ) as pipeline:
                pipeline.process_file(
                    self.select_file_path,
                    website=site,
                    appoint_number=appoint_number,
                    appoint_url=appoint_url,
                )

        self._spawn_worker(_task)

    def crop_selected_thumb(self) -> None:
        filepath, _ = QtWidgets.QFileDialog.getOpenFileName(
            self, "选取缩略图", self.Ui.lineEdit_movie_path.text(), "Images (*.jpg *.png);;All Files(*)"
        )
        if not filepath:
            return
        src = Path(filepath)
        dst = src.with_name(src.name.replace("-thumb", "-poster") if "-thumb" in src.name else f"{src.stem}-poster.jpg")
        crop_poster_from_thumb(src, dst, mode=0)
        fix_poster_aspect(dst)
        self._append_log(f"[+] Poster cropped (local geometric crop): {dst}")

    def start_flatten_movies(self) -> None:
        self.save_config_from_ui()
        self.Ui.stackedWidget.setCurrentIndex(4)

        def _task(w: WorkerThread) -> None:
            with ScrapingPipeline(self.config, on_log=w.log_signal.emit) as pipeline:
                moved = pipeline.flatten_movies()
                w.log_signal.emit(f"[+] Moved {len(moved)} movies into Movie_moved")

        self._spawn_worker(_task)

    def start_emby_sync(self, *, dry_run: bool) -> None:
        self.save_config_from_ui()
        self.Ui.stackedWidget.setCurrentIndex(4)

        def _task(w: WorkerThread) -> None:
            with HttpClient.from_config(self.config) as http:
                emby = EmbyClient(self.config.emby, http)
                matched = emby.sync_actor_folder("Actor", dry_run=dry_run)
                verb = "Matched" if dry_run else "Uploaded"
                for name, pic in matched:
                    w.log_signal.emit(f"[+] {verb}: {name} <- {pic.name}")
                w.log_signal.emit(f"[+] Emby sync total: {len(matched)}")

        self._spawn_worker(_task)


if __name__ == "__main__":
    app = QApplication(sys.argv)
    win = AvdcMainWindow()
    win.show()
    sys.exit(app.exec())
