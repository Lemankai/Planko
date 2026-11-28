import { ChangeDetectionStrategy, Component, DestroyRef, HostListener, OnInit, effect, inject, signal } from '@angular/core';
import { Router, NavigationEnd, RouterOutlet, RouterLink, RouterLinkActive } from '@angular/router';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { debounceTime, filter } from 'rxjs/operators';
import { ButtonModule } from 'primeng/button';
import { DialogModule } from 'primeng/dialog';
import { ToastModule } from 'primeng/toast';
import { MessageService } from 'primeng/api';
import { AuthService } from '../../core/services/auth.service';
import { ProjectService } from '../../core/services/project.service';
import { ProjectWithTaskCount } from '../../core/models/project.model';
import { PanelService } from '../../core/services/panel.service';
import { LayoutService } from '../../core/services/layout.service';
import { environment } from '../../../environments/environment';

@Component({
  selector: 'app-shell',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterOutlet, RouterLink, RouterLinkActive, ButtonModule, DialogModule, ToastModule],
  providers: [MessageService],
  templateUrl: './app-shell.component.html',
  styleUrl: './app-shell.component.scss',
})
export class AppShellComponent implements OnInit {
  protected readonly auth = inject(AuthService);
  protected readonly panelService = inject(PanelService);
  protected readonly layoutService = inject(LayoutService);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly projectService = inject(ProjectService);
  private readonly messageService = inject(MessageService);

  protected readonly appName = environment.appName;

  readonly sidebarCollapsed = signal(false);
  readonly sidebarMobileOpen = signal(false);
  readonly projects = signal<ProjectWithTaskCount[]>([]);

  // Install modal
  installDialogVisible = false;

  // uses same _planko_set upsert as api-tokens — never overwrites existing keys
  // eslint-disable-next-line no-template-curly-in-string
  readonly installCommand: string = [
    '# Paste this into your project to install the Planko basics.',
    '_planko_set() { f="$1"; k="$2"; v="$3"; mkdir -p "$(dirname "$f")"; touch "$f"; t="$(mktemp)"; grep -v "^${k}=" "$f" 2>/dev/null > "$t"; printf \'%s=%s\\n\' "$k" "$v" >> "$t"; mv "$t" "$f"; }',
    `_planko_set .planko PLANKO_BASE_URL ${window.location.origin}/api/v1`,
    "grep -qxF '.planko' .gitignore 2>/dev/null || echo '.planko' >> .gitignore",
    'mkdir -p .claude/commands',
    "echo \"\\u2713 Planko URL saved to .planko (existing keys preserved). Next: add an API token from Settings → API Tokens, and copy the planko-api / planko-dev commands into .claude/commands/.\"",
  ].join('\n');

  openInstallDialog(): void {
    this.installDialogVisible = true;
  }

  async copyInstallCommand(): Promise<void> {
    try {
      await navigator.clipboard.writeText(this.installCommand);
      this.messageService.add({ severity: 'success', summary: 'Copied', detail: 'Install command copied to clipboard' });
    } catch {
      this.messageService.add({ severity: 'warn', summary: 'Copy manually', detail: 'Auto-copy failed — please select and copy the command manually' });
    }
  }

  constructor() {
    effect(() => {
      if (this.panelService.anyOpen()) {
        const scrollbarWidth = window.innerWidth - document.documentElement.clientWidth;
        document.body.style.overflow = 'hidden';
        document.body.style.paddingRight = `${scrollbarWidth}px`;
      } else {
        document.body.style.overflow = '';
        document.body.style.paddingRight = '';
      }
    });

    this.router.events.pipe(
      filter(e => e instanceof NavigationEnd),
      takeUntilDestroyed(this.destroyRef)
    ).subscribe(() => this.sidebarMobileOpen.set(false));

    // Reload project list when navigating to the project list page
    this.router.events.pipe(
      filter(e => e instanceof NavigationEnd && (e as NavigationEnd).urlAfterRedirects.startsWith('/projects')),
      debounceTime(100),
      takeUntilDestroyed(this.destroyRef)
    ).subscribe(() => this.loadProjects());
  }

  ngOnInit(): void {
    this.loadProjects();
  }

  private loadProjects(): void {
    this.projectService.list()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(data => this.projects.set(data));
  }

  @HostListener('document:keydown.escape')
  onEscapeKey(): void {
    if (this.panelService.center().isOpen) { this.panelService.close('center'); return; }
    if (this.panelService.left().isOpen) { this.panelService.close('left'); return; }
    if (this.panelService.right().isOpen) { this.panelService.close('right'); return; }
  }

  toggleSidebar(): void {
    this.sidebarCollapsed.update(v => !v);
  }

  toggleMobileSidebar(): void {
    this.sidebarMobileOpen.update(v => !v);
  }

  closeMobileSidebar(): void {
    this.sidebarMobileOpen.set(false);
  }
}
