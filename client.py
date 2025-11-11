# gui.py
import sys
import json
import os
import time
from dataclasses import dataclass, field
from typing import Callable, Dict, Optional, List

from PyQt6.QtWidgets import (
    QApplication, QMainWindow, QWidget, QVBoxLayout, QHBoxLayout,
    QPushButton, QTextEdit, QStatusBar, QLabel, QTableWidget, QTableWidgetItem,
    QHeaderView, QTabWidget, QFileDialog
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

# --- Data class for defining a workflow ---
@dataclass
class Workflow:
    name: str
    button: QPushButton
    target_tab: QWidget
    initial_tool: str
    initial_args: Dict = field(default_factory=dict)
    result_handler: Callable = None
    requires_file_dialog: bool = False
    file_dialog_title: str = ""
    file_dialog_filter: str = ""
    llm_follow_up_task: Optional[str] = None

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
        self.workflows_label = QLabel(i18n.get_text("controls.workflows_label"))
        self.btn_analyze_processes = QPushButton(i18n.get_text("controls.analyze_processes_btn"))
        self.btn_analyze_local_slm = QPushButton(i18n.get_text("controls.analyze_local_slm_btn"))
        self.btn_summarize_log = QPushButton(i18n.get_text("controls.summarize_log_btn"))
        self.btn_check_aide = QPushButton(i18n.get_text("controls.check_aide_btn"))
        self.btn_list_services = QPushButton(i18n.get_text("controls.list_services_btn"))
        self.btn_list_docker = QPushButton(i18n.get_text("controls.list_docker_btn"))
        self.btn_verify_audit = QPushButton(i18n.get_text("controls.verify_audit_btn"))
        self.btn_list_kestra = QPushButton(i18n.get_text("controls.list_kestra_btn"))
        self.btn_toggle_auto_refresh = QPushButton(i18n.get_text("controls.start_auto_refresh_btn")) # This one is special, not a standard workflow
        self.btn_toggle_auto_refresh.setCheckable(True)
        control_layout.addWidget(self.workflows_label)
        control_layout.addWidget(self.btn_analyze_processes)
        control_layout.addWidget(self.btn_analyze_local_slm)
        control_layout.addWidget(self.btn_summarize_log)
        control_layout.addWidget(self.btn_check_aide)
        control_layout.addWidget(self.btn_list_services)
        control_layout.addWidget(self.btn_list_docker)
        control_layout.addWidget(self.btn_verify_audit)
        control_layout.addWidget(self.btn_list_kestra)
        control_layout.addStretch()
        control_layout.addWidget(self.btn_toggle_auto_refresh)

        self.workflow_buttons = [self.btn_analyze_processes, self.btn_analyze_local_slm, self.btn_summarize_log, self.btn_check_aide, self.btn_list_services, self.btn_list_docker, self.btn_verify_audit, self.btn_list_kestra]
        
        # --- Zone d'affichage (onglets) ---
        self.tabs = QTabWidget()
        
        # Création des onglets à partir de nos classes dédiées
        self.process_tab = ProcessTab()
        self.log_summary_tab = BaseTextTab()
        self.aide_report_tab = BaseTextTab(font_family="Courier")
        self.services_tab = ServicesTab()
        self.docker_tab = DockerTab()
        self.audit_log_tab = AuditLogTab()
        self.kestra_tab = BaseTextTab() # Pour l'instant, un simple onglet texte
        self.ai_chat_tab = AiChatTab()
        self.raw_logs_tab = BaseTextTab(font_family="Courier")

        # Ajout des onglets au QTabWidget
        self.tabs.addTab(self.process_tab, i18n.get_text("tabs.process_list"))
        self.tabs.addTab(self.log_summary_tab, i18n.get_text("tabs.log_summary"))
        self.tabs.addTab(self.aide_report_tab, i18n.get_text("tabs.aide_report"))
        self.tabs.addTab(self.services_tab, i18n.get_text("tabs.services"))
        self.tabs.addTab(self.docker_tab, i18n.get_text("tabs.docker_containers"))
        self.tabs.addTab(self.audit_log_tab, i18n.get_text("tabs.audit_log"))
        self.tabs.addTab(self.kestra_tab, i18n.get_text("tabs.kestra_flows"))
        self.tabs.addTab(self.ai_chat_tab, i18n.get_text("tabs.ai_chat"))
        self.tabs.addTab(self.raw_logs_tab, i18n.get_text("tabs.raw_logs"))

        self.main_layout.addWidget(control_widget)
        self.main_layout.addWidget(self.tabs)

        self.setStatusBar(QStatusBar(self))

        # Connexion des signaux depuis l'onglet de chat
        self.ai_chat_tab.send_chat_signal.connect(self.run_ai_chat)
        self.ai_chat_tab.clear_context_signal.connect(self.clear_ai_chat_context)

        # --- Initialisation du client ---
        self.client = None
        self.session_token = None
        self.ai_conversation_history = []
        self.last_workflow_context = None
        self.worker_thread = None
        self.workflows: Dict[str, Workflow] = {}

        # --- Timer for auto-refresh ---
        self.process_refresh_timer = QTimer(self)
        self.process_refresh_timer.setInterval(10000)  # 10 seconds
        self.process_refresh_timer.timeout.connect(self.run_auto_process_refresh)

        self.setup_workflows()
        self.connect_signals()

        self.start_mcp_client()

    def setup_workflows(self):
        self.workflows = {
            "analyze_processes": Workflow(
                name="analyze_processes",
                button=self.btn_analyze_processes,
                target_tab=self.process_tab,
                initial_tool="system_listProcesses",
                result_handler=self.handle_process_list_result,
                llm_follow_up_task="From the following JSON list of processes, identify the process (by name and PID) that uses the most CPU. Respond with only the name and PID."
            ),
            "analyze_local_slm": Workflow(
                name="analyze_local_slm",
                button=self.btn_analyze_local_slm,
                target_tab=self.ai_chat_tab,
                initial_tool="llm_local_analyzeText",
                result_handler=self.handle_llm_result_from_workflow,
                requires_file_dialog=False, # Could be changed to ask for context
                llm_follow_up_task=None # The initial tool is already the LLM
            ),
            "summarize_log": Workflow(
                name="summarize_log",
                button=self.btn_summarize_log,
                target_tab=self.log_summary_tab,
                initial_tool="filesystem_readLogTail",
                result_handler=self.handle_log_tail_result,
                requires_file_dialog=True,
                file_dialog_title=i18n.get_text("dialogs.select_log_file_title"),
                file_dialog_filter=i18n.get_text("dialogs.log_files_filter"),
                llm_follow_up_task="Summarize the following log entries in one or two sentences, focusing on the most critical events."
            ),
            "check_aide": Workflow(
                name="check_aide",
                button=self.btn_check_aide,
                target_tab=self.aide_report_tab,
                initial_tool="security_checkAideIntegrity",
                result_handler=self.handle_aide_check_result
            ),
            "list_services": Workflow(
                name="list_services",
                button=self.btn_list_services,
                target_tab=self.services_tab,
                initial_tool="services_listSystemdServices",
                result_handler=self.handle_list_services_result
            ),
            "list_docker": Workflow(
                name="list_docker",
                button=self.btn_list_docker,
                target_tab=self.docker_tab,
                initial_tool="docker_listContainers",
                result_handler=self.handle_list_docker_result
            ),
            "verify_audit": Workflow(
                name="verify_audit",
                button=self.btn_verify_audit,
                target_tab=self.audit_log_tab,
                initial_tool="audit_getAndVerifyLog",
                result_handler=self.handle_verify_audit_result
            ),
            "list_kestra": Workflow(
                name="list_kestra",
                button=self.btn_list_kestra,
                target_tab=self.kestra_tab,
                initial_tool="kestra_listFlows",
                result_handler=self.handle_list_kestra_result
            ),
        }

    def connect_signals(self):
        for workflow in self.workflows.values():
            workflow.button.clicked.connect(lambda checked=False, w=workflow: self.run_workflow(w))

        self.btn_toggle_auto_refresh.toggled.connect(self.toggle_process_auto_refresh)
        self.docker_tab.action_requested.connect(self.handle_docker_action)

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

    def set_workflow_buttons_enabled(self, enabled: bool):
        for button in self.workflow_buttons:
            button.setEnabled(enabled)

    def run_workflow(self, workflow: Workflow):
        if not self.client:
            self.log_message(i18n.get_text("messages.client_not_started"))
            if not self.start_mcp_client():
                return

        args = workflow.initial_args.copy()

        if workflow.requires_file_dialog:
            file_path, _ = QFileDialog.getOpenFileName(self, workflow.file_dialog_title, "", workflow.file_dialog_filter)
            if not file_path:
                self.log_message(i18n.get_text("messages.operation_cancelled"))
                return
            
            if workflow.name == "summarize_log":
                # Special handling for log summary to set whitelist and args
                log_dir = os.path.dirname(file_path)
                self.client.env["MASAQ_LOG_DIRECTORY_WHITELIST"] = log_dir
                args.update({"path": file_path, "lines": 50})

        self.log_message(i18n.get_text(f"workflows.{workflow.name}_start", *([file_path] if 'file_path' in locals() else [])))
        
        # For local SLM, we don't want to disable other buttons as it's a direct chat-like interaction
        if workflow.name != "analyze_local_slm":
            self.set_workflow_buttons_enabled(False)
        else: # Special handling for local SLM to ask for a prompt
            self.ai_chat_tab.ask_for_prompt("Veuillez entrer votre question pour le SLM local :")

        self.tabs.setCurrentWidget(workflow.target_tab)

        if workflow.target_tab in [self.log_summary_tab, self.aide_report_tab, self.kestra_tab]:
            workflow.target_tab.clear()
        
        if workflow.name == "check_aide":
             self.aide_report_tab.append(f"<i>{i18n.get_text('workflows.aide_check_warning')}</i>\n")

        # The result handler is now a generic one that takes the workflow object
        self.run_task(workflow.initial_tool, args, lambda tool, res, w=workflow: self.handle_workflow_result(w, tool, res))

    def run_auto_process_refresh(self):
        if not self.client:
            self.log_message(i18n.get_text("messages.client_not_started"))
            if not self.start_mcp_client():
                return
        
        self.log_message(i18n.get_text("workflows.auto_process_refresh_start"))
        self.tabs.setCurrentWidget(self.process_tab)
        # Use a separate handler for auto-refresh to avoid triggering the LLM
        self.run_task("system_listProcesses", {}, self.handle_auto_process_result)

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
        self.run_task("llm_analyzeText", {"text": "", "task": final_task}, self.handle_llm_result)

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

    def finalize_workflow(self, workflow_content: str):
        self.last_workflow_context = workflow_content
        self.log_message(i18n.get_text("chat.context_set_msg"))
        self.set_workflow_buttons_enabled(True)

    def handle_workflow_result(self, workflow: Workflow, tool_name: str, result_json: str):
        self.raw_logs_tab.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        content = result_data['content'][0]['text']

        # Step 1: Handle the result of the initial tool call
        if workflow.result_handler:
            workflow.result_handler(content)

        # Step 2: If there's a follow-up LLM task, run it
        if workflow.llm_follow_up_task and tool_name != "llm_analyzeText":
            self.log_message(i18n.get_text("workflows.sending_to_llm"))
            self.run_task("llm_analyzeText", {"text": content, "task": workflow.llm_follow_up_task}, lambda tool, res, w=workflow: self.handle_workflow_result(w, tool, res))
        # Step 3: Handle the result of the LLM follow-up
        elif tool_name == "llm_analyzeText":
            self.handle_llm_result(tool_name, result_json, from_workflow=True)
            self.finalize_workflow(content) # Finalize with the LLM response as context
        # Step 4: No LLM follow-up, so the workflow is done
        else:
            self.finalize_workflow(content)

    def handle_auto_process_result(self, tool_name, result_json):
        # This handler only updates the table and does not trigger the LLM
        self.log_message(i18n.get_text("workflows.auto_process_list_received"))
        result_data = json.loads(result_json)
        processes_list_json = result_data['content'][0]['text']
        self.update_process_table(processes_list_json)

    def handle_llm_result(self, tool_name: str, result_json: str, from_workflow: bool = False):
        self.raw_logs_tab.append(f"--- Résultat brut pour {tool_name} ---\n{result_json}")
        result_data = json.loads(result_json)
        llm_response = result_data['content'][0]['text']

        if from_workflow:
            self.log_message(i18n.get_text("workflows.llm_analysis_received"))
            # Display result in the appropriate tab
            current_tab = self.tabs.currentWidget()
            if isinstance(current_tab, BaseTextTab):
                if current_tab == self.log_summary_tab:
                    current_tab.append(f"\n--- {i18n.get_text('workflows.ai_summary_header')} ---\n{llm_response}")
                else:
                    current_tab.append(f"\n--- {i18n.get_text('workflows.ai_analysis_header')} ---\n{llm_response}")
            else:
                self.log_message(i18n.get_text("workflows.llm_result_display", llm_response))
            self.last_workflow_context = llm_response
            self.log_message(i18n.get_text("chat.context_set_msg"))
        else: # From AI Chat tab
            # If the response is from the local SLM workflow, we might want to handle it differently
            if tool_name == "llm_local_analyzeText":
                self.finalize_workflow(llm_response)

            self.log_message(i18n.get_text("workflows.llm_response_received"))
            self.ai_conversation_history.append({"role": "assistant", "content": llm_response})
            self.ai_chat_tab.append_history(i18n.get_text("chat.ai_prefix", llm_response))
            self.ai_chat_tab.set_buttons_enabled(True)

    # --- Specific result handlers for initial tool calls ---

    def handle_llm_result_from_workflow(self, content: str):
        self.log_message(i18n.get_text("workflows.llm_response_received"))
        self.ai_chat_tab.append_history(i18n.get_text("chat.ai_prefix", content))

    def handle_process_list_result(self, content: str):
        self.log_message(i18n.get_text("workflows.process_list_received"))
        self.update_process_table(content)

    def handle_log_tail_result(self, content: str):
        self.log_message(i18n.get_text("workflows.log_content_received"))
        self.log_summary_tab.append(i18n.get_text("workflows.log_extract_header"))
        self.log_summary_tab.append(content)
        self.log_summary_tab.append(i18n.get_text("workflows.log_summary_separator"))

    def handle_aide_check_result(self, content: str):
        self.log_message(i18n.get_text("workflows.aide_check_finished"))
        self.aide_report_tab.append("\n" + "="*20 + "\n")
        self.aide_report_tab.append(content)

    def handle_list_services_result(self, content: str):
        self.log_message(i18n.get_text("workflows.services_list_received"))
        self.update_services_table(content)

    def handle_list_docker_result(self, content: str):
        self.log_message(i18n.get_text("workflows.docker_list_received"))
        self.update_docker_table(content)

    def handle_list_kestra_result(self, content: str):
        self.log_message(i18n.get_text("workflows.kestra_list_received"))
        self.kestra_tab.append(content)

    def handle_docker_action_result(self, tool_name, result_json):
        result_data = json.loads(result_json)
        result_text = result_data['content'][0]['text']
        self.log_message(result_text)
        # Refresh the list after the action
        self.run_workflow(self.workflows["list_docker"])

    def handle_verify_audit_result(self, content: str):
        try:
            log_entries = json.loads(content)
            self.log_message(i18n.get_text("workflows.verify_audit_success", len(log_entries)))
            self.audit_log_tab.update_table(log_entries)
        except json.JSONDecodeError:
            self.log_message(i18n.get_text("workflows.verify_audit_failed"))
            self.audit_log_tab.show_error(content)
        
        # This workflow doesn't set context, so we just re-enable buttons.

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
        self.set_workflow_buttons_enabled(True)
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
