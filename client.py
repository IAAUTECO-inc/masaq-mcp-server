# gui.py
import sys
import json
import os
import subprocess
import secrets
import time
from PyQt6.QtWidgets import (
    QApplication, QMainWindow, QWidget, QVBoxLayout, QHBoxLayout,
    QPushButton, QTextEdit, QStatusBar, QLabel, QTableWidget, QTableWidgetItem,
    QHeaderView, QTabWidget, QFileDialog, QLineEdit
)
from PyQt6.QtCore import QThread, QObject, pyqtSignal, pyqtSlot, QTimer

# Importe notre client depuis le fichier dédié
from mcp_client import MCPClient, MCPError
# Importe notre système de traduction
import i18n
# Importe nos nouveaux widgets d'onglets
from ui_tabs import ProcessTab, ServicesTab, DockerTab, AuditLogTab, BaseTextTab, AiChatTab

i18n.load_language(os.getenv("MASAQ_LANG", "fr"))

# Le Worker exécute une tâche dans un thread séparé pour ne pas bloquer l'interface
class Worker(QObject):
    finished = pyqtSignal()
    error = pyqtSignal(str)
    result = pyqtSignal(str, str) # tool_name, result_json

    def __init__(self, client, tool_name, args):
        super().__init__()
        self.client = client
        self.tool_name = tool_name
        self.args = args

    @pyqtSlot()
    def run(self):
        try:
            res = self.client.call(self.tool_name, self.args)
            self.result.emit(self.tool_name, json.dumps(res, indent=2))
        except Exception as e:
            self.error.emit(str(e))
        finally:
            self.finished.emit()

# La fenêtre principale de notre application
class MainWindow(QMainWindow):
    def __init__(self):
        super().__init__()
        self.setWindowTitle(i18n.get_text("window.title"))
        self.setGeometry(100, 100, 900, 700)

        # --- Widgets principaux ---
        self.central_widget = QWidget()
        self.setCentralWidget(self.central_widget)
        self.main_layout = QVBoxLayout(self.central_widget)

        # --- Zone de contrôle (haut) ---
        control_widget = QWidget()
        control_layout = QHBoxLayout(control_widget)
        self.label = QLabel(i18n.get_text("controls.workflows_label"))
        self.btn_analyze_processes = QPushButton(i18n.get_text("controls.analyze_processes_btn"))
        self.btn_summarize_log = QPushButton(i18n.get_text("controls.summarize_log_btn"))
        self.btn_check_aide = QPushButton(i18n.get_text("controls.check_aide_btn"))
        self.btn_list_services = QPushButton(i18n.get_text("controls.list_services_btn"))
        self.btn_list_docker = QPushButton(i18n.get_text("controls.list_docker_btn"))
        self.btn_verify_audit = QPushButton(i18n.get_text("controls.verify_audit_btn"))
        self.btn_toggle_auto_refresh = QPushButton(i18n.get_text("controls.start_auto_refresh_btn"))
        self.btn_toggle_auto_refresh.setCheckable(True)
        control_layout.addWidget(self.label)
        control_layout.addWidget(self.btn_analyze_processes)
        control_layout.addWidget(self.btn_summarize_log)
        control_layout.addWidget(self.btn_check_aide)
        control_layout.addWidget(self.btn_list_services)
        control_layout.addWidget(self.btn_list_docker)
        control_layout.addWidget(self.btn_verify_audit)
        control_layout.addStretch()
        control_layout.addWidget(self.btn_toggle_auto_refresh)
        
        # --- Zone d'affichage (onglets) ---
        self.tabs = QTabWidget()
        
        # Création des onglets à partir de nos classes dédiées
        self.process_tab = ProcessTab()
        self.log_summary_tab = BaseTextTab()
        self.aide_report_tab = BaseTextTab(font_family="Courier")
        self.services_tab = ServicesTab()
        self.docker_tab = DockerTab()
        self.audit_log_tab = AuditLogTab()
        self.ai_chat_tab = AiChatTab()
        self.raw_logs_tab = BaseTextTab(font_family="Courier")

        # Ajout des onglets au QTabWidget
        self.tabs.addTab(self.process_tab, i18n.get_text("tabs.process_list"))
        self.tabs.addTab(self.log_summary_tab, i18n.get_text("tabs.log_summary"))
        self.tabs.addTab(self.aide_report_tab, i18n.get_text("tabs.aide_report"))
        self.tabs.addTab(self.services_tab, i18n.get_text("tabs.services"))
        self.tabs.addTab(self.docker_tab, i18n.get_text("tabs.docker_containers"))
        self.tabs.addTab(self.audit_log_tab, i18n.get_text("tabs.audit_log"))
        self.tabs.addTab(self.ai_chat_tab, i18n.get_text("tabs.ai_chat"))
        self.tabs.addTab(self.raw_logs_tab, i18n.get_text("tabs.raw_logs"))

        self.main_layout.addWidget(control_widget)
        self.main_layout.addWidget(self.tabs)

        self.setStatusBar(QStatusBar(self))

        # --- Connexions ---
        self.btn_analyze_processes.clicked.connect(self.run_manual_process_analysis)
        self.btn_summarize_log.clicked.connect(self.run_log_summary_workflow)
        self.btn_toggle_auto_refresh.toggled.connect(self.toggle_process_auto_refresh)
        self.btn_check_aide.clicked.connect(self.run_aide_check_workflow)
        self.btn_list_services.clicked.connect(self.run_list_services_workflow)
        self.btn_list_docker.clicked.connect(self.run_list_docker_workflow)
        self.docker_tab.action_requested.connect(self.handle_docker_action)
        self.btn_verify_audit.clicked.connect(self.run_verify_audit_workflow)

        # Connexion des signaux depuis l'onglet de chat
        self.ai_chat_tab.send_chat_signal.connect(self.run_ai_chat)
        self.ai_chat_tab.clear_context_signal.connect(self.clear_ai_chat_context)

        # --- Initialisation du client ---
        self.client = None
        self.session_token = None
        self.ai_conversation_history = []
        self.last_workflow_context = None
        self.worker_thread = None

        # --- Timer for auto-refresh ---
        self.process_refresh_timer = QTimer(self)
        self.process_refresh_timer.setInterval(10000)  # 10 seconds
        self.process_refresh_timer.timeout.connect(self.run_auto_process_refresh)

        self.start_mcp_client()

    def start_mcp_client(self):
        if self.client: return True
        
        server_binary = "./masaq-mcp-server"
        # La compilation est maintenant gérée par `build.sh`.
        # Nous vérifions simplement si le binaire existe.
        if not os.path.exists(server_binary):
            self.log_message(i18n.get_text("messages.server_binary_not_found", server_binary))
            return False
        
        try:
            self.log_message(i18n.get_text("messages.starting_mcp_client"))
            # The client must now use a pre-configured token.
            self.session_token = os.getenv("MASAQ_AUTH_TOKEN")
            if not self.session_token:
                self.log_message(i18n.get_text("messages.token_not_found"))
                return False

            self.client = MCPClient(server_binary, auth_token=self.session_token)
            server_info = self.client.initialize()
            self.log_message(i18n.get_text("messages.client_initialized", server_info['serverInfo']['name'], server_info['serverInfo']['version']))
            return True
        except Exception as e:
            self.log_message(i18n.get_text("messages.client_start_failed", e))
            self.client = None
            return False

    def log_message(self, message):
        self.raw_logs_tab.append(i18n.get_text("messages.log_with_time", time.strftime('%H:%M:%S'), message))
        self.statusBar().showMessage(message, 5000)

    def run_manual_process_analysis(self):
        if not self.client:
            self.log_message(i18n.get_text("messages.client_not_started"))
            if not self.start_mcp_client():
                return

        self.log_message(i18n.get_text("workflows.manual_process_analysis_start"))
        self.btn_analyze_processes.setEnabled(False)
        self.tabs.setCurrentWidget(self.process_tab) # Afficher l'onglet des processus
        self.run_task("system_listProcesses", {}, self.handle_manual_process_result)

    def run_auto_process_refresh(self):
        if not self.client:
            self.log_message(i18n.get_text("messages.client_not_started"))
            if not self.start_mcp_client():
                return

        self.log_message(i18n.get_text("workflows.auto_process_refresh_start"))
        self.tabs.setCurrentWidget(self.process_tab)
        # Use a separate handler for auto-refresh to avoid triggering the LLM
        self.run_task("system_listProcesses", {}, self.handle_auto_process_result)

    def run_log_summary_workflow(self):
        if not self.client:
            self.log_message(i18n.get_text("messages.client_not_started"))
            if not self.start_mcp_client():
                return

        file_path, _ = QFileDialog.getOpenFileName(self, i18n.get_text("dialogs.select_log_file_title"), "", i18n.get_text("dialogs.log_files_filter"))
        
        if not file_path:
            self.log_message(i18n.get_text("messages.operation_cancelled"))
            return

        self.log_message(i18n.get_text("workflows.log_summary_start", file_path))
        self.btn_summarize_log.setEnabled(False)
        self.tabs.setCurrentWidget(self.log_summary_tab)
        self.log_summary_tab.clear()

        # Set the whitelist directory for the server process
        log_dir = os.path.dirname(file_path)
        self.client.env["MASAQ_LOG_DIRECTORY_WHITELIST"] = log_dir
        
        self.run_task("filesystem_readLogTail", {"path": file_path, "lines": 50}, self.handle_log_summary_result)

    @pyqtSlot(str)
    def run_ai_chat(self, user_text):
        if not self.client:
            self.log_message(i18n.get_text("messages.client_not_started"))
            return

        self.log_message(i18n.get_text("chat.question_msg", user_text))
        self.ai_chat_tab.append_history(i18n.get_text("chat.you_prefix", user_text))
        self.ai_chat_tab.clear_input()
        self.ai_chat_tab.set_buttons_enabled(False)
        self.tabs.setCurrentWidget(self.ai_chat_tab)

        # --- Construction du prompt avec contexte et historique ---
        prompt_parts = []
        if self.last_workflow_context:
            self.log_message(i18n.get_text("chat.using_context_msg"))
            prompt_parts.append(i18n.get_text("chat.context_header", self.last_workflow_context))

        if self.ai_conversation_history:
            history_str = "\n".join([f"{msg['role']}: {msg['content']}" for msg in self.ai_conversation_history])
            prompt_parts.append(i18n.get_text("chat.history_header", history_str))

        prompt_parts.append(i18n.get_text("chat.question_header", user_text))
        final_task = "\n\n".join(prompt_parts)
        
        self.ai_conversation_history.append({"role": "user", "content": user_text})

        # We use the 'task' parameter for the user's question.
        self.run_task("llm_analyzeText", {"text": "", "task": final_task}, self.handle_ai_chat_result)

    def run_aide_check_workflow(self):
        if not self.client:
            self.log_message(i18n.get_text("messages.client_not_started"))
            return

        self.log_message(i18n.get_text("workflows.aide_check_start"))
        self.btn_check_aide.setEnabled(False)
        self.tabs.setCurrentWidget(self.aide_report_tab)
        self.aide_report_tab.clear()
        self.aide_report_tab.append(f"<i>{i18n.get_text('workflows.aide_check_warning')}</i>\n")

        # This handler is specific to the AIDE check result
        self.run_task("security_checkAideIntegrity", {}, self.handle_aide_check_result)

    def run_list_services_workflow(self):
        if not self.client:
            self.log_message(i18n.get_text("messages.client_not_started"))
            return

        self.log_message(i18n.get_text("workflows.list_services_start"))
        self.btn_list_services.setEnabled(False)
        self.tabs.setCurrentWidget(self.services_tab)
        self.run_task("services_listSystemdServices", {}, self.handle_list_services_result)

    def run_list_docker_workflow(self):
        if not self.client:
            self.log_message(i18n.get_text("messages.client_not_started"))
            return

        self.log_message(i18n.get_text("workflows.list_docker_start"))
        self.btn_list_docker.setEnabled(False)
        self.tabs.setCurrentWidget(self.docker_tab)
        self.run_task("docker_listContainers", {}, self.handle_list_docker_result)

    @pyqtSlot(str, str)
    def handle_docker_action(self, action, container_id):
        tool_map = {
            "start": "docker_startContainer",
            "stop": "docker_stopContainer",
            "restart": "docker_restartContainer",
        }
        tool_name = tool_map.get(action)
        if not tool_name:
            return

        self.log_message(i18n.get_text(f"workflows.docker_{action}_start", container_id))
        
        # Disable buttons during action
        self.docker_tab.start_button.setEnabled(False)
        self.docker_tab.stop_button.setEnabled(False)
        self.docker_tab.restart_button.setEnabled(False)

        self.run_task(tool_name, {"containerID": container_id}, self.handle_docker_action_result)

    def run_verify_audit_workflow(self):
        if not self.client:
            self.log_message(i18n.get_text("messages.client_not_started"))
            return

        self.log_message(i18n.get_text("workflows.verify_audit_start"))
        self.btn_verify_audit.setEnabled(False)
        self.tabs.setCurrentWidget(self.audit_log_tab)
        self.run_task("audit_getAndVerifyLog", {}, self.handle_verify_audit_result)

    def clear_ai_chat_context(self):
        """Efface le contexte de conversation de l'IA."""
        self.last_workflow_context = None
        self.ai_conversation_history = []
        self.log_message(i18n.get_text("chat.context_cleared_msg"))
        self.ai_chat_tab.append_history(f"<i>{i18n.get_text('chat.context_cleared_msg')}</i>")

    def toggle_process_auto_refresh(self, checked):
        if checked:
            self.process_refresh_timer.start()
            self.btn_toggle_auto_refresh.setText(i18n.get_text("controls.stop_auto_refresh_btn"))
            self.log_message(i18n.get_text("messages.auto_refresh_started"))
            self.run_auto_process_refresh()  # Run once immediately
        else:
            self.process_refresh_timer.stop()
            self.btn_toggle_auto_refresh.setText(i18n.get_text("controls.start_auto_refresh_btn"))
            self.log_message(i18n.get_text("messages.auto_refresh_stopped"))

    def handle_manual_process_result(self, tool_name, result_json):
        self.raw_logs_tab.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        content = result_data['content'][0]['text']
        
        if tool_name == "system_listProcesses":
            self.log_message(i18n.get_text("workflows.process_list_received"))
            self.update_process_table(content)
            
            self.log_message(i18n.get_text("workflows.sending_to_llm"))
            analysis_task = "From the following JSON list of processes, identify the process (by name and PID) that uses the most CPU. Respond with only the name and PID."
            self.run_task("llm_analyzeText", {"text": content, "task": analysis_task}, self.handle_manual_process_result)

        elif tool_name == "llm_analyzeText":
            self.log_message(i18n.get_text("workflows.llm_analysis_received"))
            self.log_message(i18n.get_text("workflows.llm_identified_process", content))
            self.last_workflow_context = content
            self.log_message(i18n.get_text("chat.context_set_msg"))
            self.btn_analyze_processes.setEnabled(True)

    def handle_auto_process_result(self, tool_name, result_json):
        # This handler only updates the table and does not trigger the LLM
        if tool_name == "system_listProcesses":
            self.log_message(i18n.get_text("workflows.auto_process_list_received"))
            result_data = json.loads(result_json)
            processes_list_json = result_data['content'][0]['text']
            self.update_process_table(processes_list_json)

    def handle_log_summary_result(self, tool_name, result_json):
        self.raw_logs_tab.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        content = result_data['content'][0]['text']

        if tool_name == "filesystem_readLogTail":
            self.log_message(i18n.get_text("workflows.log_content_received"))
            self.log_summary_tab.append(i18n.get_text("workflows.log_extract_header"))
            self.log_summary_tab.append(content)
            self.log_summary_tab.append(i18n.get_text("workflows.log_summary_separator"))

            summarization_task = "Summarize the following log entries in one or two sentences, focusing on the most critical events."
            self.run_task("llm_analyzeText", {"text": content, "task": summarization_task}, self.handle_log_summary_result)

        elif tool_name == "llm_analyzeText":
            self.log_message(i18n.get_text("workflows.llm_summary_received"))
            self.log_summary_tab.append(i18n.get_text("workflows.ai_summary_header"))
            self.log_summary_tab.append(content)
            self.last_workflow_context = content
            self.log_message(i18n.get_text("chat.context_set_msg"))
            self.btn_summarize_log.setEnabled(True)

    def handle_ai_chat_result(self, tool_name, result_json):
        self.raw_logs_tab.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        llm_response = result_data['content'][0]['text']

        self.log_message(i18n.get_text("workflows.llm_response_received"))
        self.ai_conversation_history.append({"role": "assistant", "content": llm_response})
        self.ai_chat_tab.append_history(i18n.get_text("chat.ai_prefix", llm_response))
        self.ai_chat_tab.set_buttons_enabled(True)

    def handle_aide_check_result(self, tool_name, result_json):
        self.raw_logs_tab.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        aide_report = result_data['content'][0]['text']

        self.log_message(i18n.get_text("workflows.aide_check_finished"))
        self.aide_report_tab.append("\n" + "="*20 + "\n")
        self.aide_report_tab.append(aide_report)
        self.btn_check_aide.setEnabled(True)

    def handle_list_services_result(self, tool_name, result_json):
        self.raw_logs_tab.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        services_list_json = result_data['content'][0]['text']
        
        self.log_message(i18n.get_text("workflows.services_list_received"))
        self.update_services_table(services_list_json)
        
        self.last_workflow_context = services_list_json
        self.log_message(i18n.get_text("chat.context_set_msg"))
        self.btn_list_services.setEnabled(True)

    def handle_list_docker_result(self, tool_name, result_json):
        self.raw_logs_tab.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        docker_list_json = result_data['content'][0]['text']
        
        self.log_message(i18n.get_text("workflows.docker_list_received"))
        self.update_docker_table(docker_list_json)
        
        self.last_workflow_context = docker_list_json
        self.log_message(i18n.get_text("chat.context_set_msg"))
        self.btn_list_docker.setEnabled(True)

    def handle_docker_action_result(self, tool_name, result_json):
        result_data = json.loads(result_json)
        result_text = result_data['content'][0]['text']
        self.log_message(result_text)
        # Refresh the list after the action
        self.run_list_docker_workflow()

    def handle_verify_audit_result(self, tool_name, result_json):
        self.raw_logs_tab.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        verification_result_str = result_data['content'][0]['text']
        
        try:
            log_entries = json.loads(verification_result_str)
            self.log_message(i18n.get_text("workflows.verify_audit_success", len(log_entries)))
            self.audit_log_tab.update_table(log_entries)
        except json.JSONDecodeError:
            self.log_message(i18n.get_text("workflows.verify_audit_failed"))
            self.audit_log_tab.show_error(verification_result_str)
        
        self.btn_verify_audit.setEnabled(True)

    def update_docker_table(self, containers_json_str):
        try:
            containers = json.loads(containers_json_str)
            self.docker_tab.update_table(containers)
        except json.JSONDecodeError:
            self.display_error(i18n.get_text("workflows.decode_docker_list_error"))
            return

    def update_process_table(self, processes_json_str):
        try:
            processes = json.loads(processes_json_str)
            self.process_tab.update_table(processes)
        except json.JSONDecodeError:
            self.display_error(i18n.get_text("workflows.decode_process_list_error"))
            return

    def update_services_table(self, services_json_str):
        try:
            services = json.loads(services_json_str)
            self.services_tab.update_table(services)
        except json.JSONDecodeError:
            self.display_error(i18n.get_text("workflows.decode_services_list_error"))
            return

    def run_task(self, tool_name, args, result_handler):
        self.worker_thread = QThread()
        self.worker = Worker(self.client, tool_name, args)
        self.worker.moveToThread(self.worker_thread)

        self.worker_thread.started.connect(self.worker.run)
        self.worker.finished.connect(self.worker_thread.quit)
        self.worker.finished.connect(self.worker.deleteLater)
        self.worker_thread.finished.connect(self.worker_thread.deleteLater)
        self.worker.result.connect(result_handler)
        self.worker.error.connect(self.display_error)
        
        self.worker_thread.start()

    def display_error(self, error_message):
        self.log_message(i18n.get_text("messages.task_failed", error_message))
        self.btn_analyze_processes.setEnabled(True)
        self.btn_summarize_log.setEnabled(True)
        self.btn_check_aide.setEnabled(True)
        self.btn_list_services.setEnabled(True)
        self.btn_list_docker.setEnabled(True)
        self.btn_verify_audit.setEnabled(True)
        self.ai_chat_tab.set_buttons_enabled(True)
        # Also stop the timer on error to avoid repeated failures
        if self.process_refresh_timer.isActive():
            self.btn_toggle_auto_refresh.setChecked(False)

    def closeEvent(self, event):
        if self.client:
            self.client.close()
        event.accept()

if __name__ == "__main__":
    app = QApplication(sys.argv)
    window = MainWindow()
    window.show()
    sys.exit(app.exec())
