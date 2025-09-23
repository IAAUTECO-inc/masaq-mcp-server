import json
from PyQt6.QtWidgets import (
    QWidget, QVBoxLayout, QHBoxLayout, QPushButton, QTextEdit, 
    QTableWidget, QLineEdit, QHeaderView, QTableWidgetItem
)
from PyQt6.QtCore import pyqtSignal

import i18n

class ProcessTab(QWidget):
    def __init__(self, parent=None):
        super().__init__(parent)
        layout = QVBoxLayout(self)
        self.table = QTableWidget()
        self.table.setSortingEnabled(True)
        layout.addWidget(self.table)
        self.setLayout(layout)

    def update_table(self, processes):
        headers = ["PID", "Name", "Username", "CPU %", "Memory %", "Command Line"]
        self.table.setColumnCount(len(headers))
        self.table.setHorizontalHeaderLabels(headers)
        self.table.setRowCount(len(processes))

        for row, proc in enumerate(processes):
            self.table.setItem(row, 0, QTableWidgetItem(str(proc.get("pid", ""))))
            self.table.setItem(row, 1, QTableWidgetItem(proc.get("name", "")))
            self.table.setItem(row, 2, QTableWidgetItem(proc.get("username", "")))
            self.table.setItem(row, 3, QTableWidgetItem(f"{proc.get('cpuPercent', 0):.2f}"))
            self.table.setItem(row, 4, QTableWidgetItem(f"{proc.get('memPercent', 0):.2f}"))
            self.table.setItem(row, 5, QTableWidgetItem(proc.get("cmdline", "")))
        
        self.table.horizontalHeader().setSectionResizeMode(QHeaderView.ResizeMode.ResizeToContents)
        self.table.horizontalHeader().setSectionResizeMode(5, QHeaderView.ResizeMode.Stretch)

class ServicesTab(QWidget):
    def __init__(self, parent=None):
        super().__init__(parent)
        layout = QVBoxLayout(self)
        self.table = QTableWidget()
        self.table.setSortingEnabled(True)
        layout.addWidget(self.table)
        self.setLayout(layout)

    def update_table(self, services):
        headers = ["Unit", "Load", "Active", "Sub", "Description"]
        self.table.setColumnCount(len(headers))
        self.table.setHorizontalHeaderLabels(headers)
        self.table.setRowCount(len(services))

        for row, service in enumerate(services):
            self.table.setItem(row, 0, QTableWidgetItem(service.get("unit", "")))
            self.table.setItem(row, 1, QTableWidgetItem(service.get("load", "")))
            self.table.setItem(row, 2, QTableWidgetItem(service.get("active", "")))
            self.table.setItem(row, 3, QTableWidgetItem(service.get("sub", "")))
            self.table.setItem(row, 4, QTableWidgetItem(service.get("description", "")))
        
        self.table.horizontalHeader().setSectionResizeMode(QHeaderView.ResizeMode.ResizeToContents)
        self.table.horizontalHeader().setSectionResizeMode(4, QHeaderView.ResizeMode.Stretch)

class DockerTab(QWidget):
    action_requested = pyqtSignal(str, str) # action, container_id

    def __init__(self, parent=None):
        super().__init__(parent)
        main_layout = QVBoxLayout(self)

        # --- Action Buttons ---
        action_layout = QHBoxLayout()
        self.start_button = QPushButton(i18n.get_text("docker.start_btn"))
        self.stop_button = QPushButton(i18n.get_text("docker.stop_btn"))
        self.restart_button = QPushButton(i18n.get_text("docker.restart_btn"))
        
        action_layout.addWidget(self.start_button)
        action_layout.addWidget(self.stop_button)
        action_layout.addWidget(self.restart_button)
        action_layout.addStretch()

        self.start_button.setEnabled(False)
        self.stop_button.setEnabled(False)
        self.restart_button.setEnabled(False)

        # --- Table ---
        self.table = QTableWidget()
        self.table.setSortingEnabled(True)
        self.table.setSelectionBehavior(QTableWidget.SelectionBehavior.SelectRows)
        self.table.setSelectionMode(QTableWidget.SelectionMode.SingleSelection)

        main_layout.addLayout(action_layout)
        main_layout.addWidget(self.table)
        self.setLayout(main_layout)

        # --- Connections ---
        self.table.itemSelectionChanged.connect(self.on_selection_changed)
        self.start_button.clicked.connect(lambda: self.on_action_clicked("start"))
        self.stop_button.clicked.connect(lambda: self.on_action_clicked("stop"))
        self.restart_button.clicked.connect(lambda: self.on_action_clicked("restart"))

    def on_selection_changed(self):
        is_selected = len(self.table.selectedItems()) > 0
        self.start_button.setEnabled(is_selected)
        self.stop_button.setEnabled(is_selected)
        self.restart_button.setEnabled(is_selected)

    def on_action_clicked(self, action):
        selected_items = self.table.selectedItems()
        if selected_items:
            row = selected_items[0].row()
            container_id_item = self.table.item(row, 0) # Assuming ID is in the first column
            if container_id_item:
                self.action_requested.emit(action, container_id_item.text())

    def update_table(self, containers):
        headers = ["ID", "Names", "Image", "State", "Status"]
        self.table.setColumnCount(len(headers))
        self.table.setHorizontalHeaderLabels(headers)
        self.table.setRowCount(len(containers))

        for row, container in enumerate(containers):
            self.table.setItem(row, 0, QTableWidgetItem(container.get("id", "")))
            self.table.setItem(row, 1, QTableWidgetItem(", ".join(container.get("names", []))))
            self.table.setItem(row, 2, QTableWidgetItem(container.get("image", "")))
            self.table.setItem(row, 3, QTableWidgetItem(container.get("state", "")))
            self.table.setItem(row, 4, QTableWidgetItem(container.get("status", "")))
        
        self.table.horizontalHeader().setSectionResizeMode(QHeaderView.ResizeMode.ResizeToContents)
        self.table.horizontalHeader().setSectionResizeMode(2, QHeaderView.ResizeMode.Stretch)

class AuditLogTab(QWidget):
    def __init__(self, parent=None):
        super().__init__(parent)
        layout = QVBoxLayout(self)
        self.table = QTableWidget()
        self.table.setSortingEnabled(True)
        layout.addWidget(self.table)
        self.setLayout(layout)

    def update_table(self, events):
        headers = ["Timestamp", "Tool Name", "Status", "Arguments", "Result", "Hash"]
        self.table.setColumnCount(len(headers))
        self.table.setHorizontalHeaderLabels(headers)
        self.table.setRowCount(len(events))

        for row, event in enumerate(events):
            ts = event.get("timestamp", "")
            if ts:
                ts = ts.split('.')[0].replace('T', ' ')

            self.table.setItem(row, 0, QTableWidgetItem(ts))
            self.table.setItem(row, 1, QTableWidgetItem(event.get("toolName", "")))
            self.table.setItem(row, 2, QTableWidgetItem(event.get("status", "")))
            
            args_str = json.dumps(event.get("arguments", {}))
            self.table.setItem(row, 3, QTableWidgetItem(args_str))
            self.table.setItem(row, 4, QTableWidgetItem(event.get("result", "")))
            self.table.setItem(row, 5, QTableWidgetItem(event.get("hash", "")))
        
        self.table.resizeColumnsToContents()

    def show_error(self, message):
        self.table.clear()
        self.table.setRowCount(1)
        self.table.setColumnCount(1)
        self.table.setHorizontalHeaderLabels(["Verification Result"])
        item = QTableWidgetItem(message)
        self.table.setItem(0, 0, item)
        self.table.horizontalHeader().setSectionResizeMode(0, QHeaderView.ResizeMode.Stretch)

class BaseTextTab(QWidget):
    def __init__(self, font_family=None, parent=None):
        super().__init__(parent)
        layout = QVBoxLayout(self)
        self.view = QTextEdit()
        self.view.setReadOnly(True)
        if font_family:
            self.view.setFontFamily(font_family)
        layout.addWidget(self.view)
        self.setLayout(layout)

    def append(self, text):
        self.view.append(text)

    def clear(self):
        self.view.clear()

class AiChatTab(QWidget):
    send_chat_signal = pyqtSignal(str)
    clear_context_signal = pyqtSignal()

    def __init__(self, parent=None):
        super().__init__(parent)
        layout = QVBoxLayout(self)
        self.history_view = QTextEdit()
        self.history_view.setReadOnly(True)

        input_layout = QHBoxLayout()
        self.input_field = QLineEdit()
        self.input_field.setPlaceholderText(i18n.get_text("chat.placeholder"))
        self.send_button = QPushButton(i18n.get_text("chat.send_btn"))
        self.clear_button = QPushButton(i18n.get_text("chat.clear_context_btn"))

        input_layout.addWidget(self.input_field)
        input_layout.addWidget(self.send_button)
        input_layout.addWidget(self.clear_button)

        layout.addWidget(self.history_view)
        layout.addLayout(input_layout)
        self.setLayout(layout)

        self.send_button.clicked.connect(self._on_send)
        self.input_field.returnPressed.connect(self._on_send)
        self.clear_button.clicked.connect(self.clear_context_signal.emit)

    def _on_send(self):
        user_text = self.input_field.text().strip()
        if user_text:
            self.send_chat_signal.emit(user_text)

    def append_history(self, html_text):
        self.history_view.append(html_text)

    def clear_input(self):
        self.input_field.clear()

    def set_buttons_enabled(self, enabled):
        self.send_button.setEnabled(enabled)
        self.clear_button.setEnabled(enabled)