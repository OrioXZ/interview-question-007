import { HttpErrorResponse } from '@angular/common/http';
import { Component, DestroyRef, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { finalize, Subscription, timer } from 'rxjs';

import { It05QueueResponse } from '../../models/it05-queue.model';
import { It05Service } from '../../services/it05.service';

type QueuePanel = 'ticket' | 'clear';
const themeStorageKey = 'it05-theme';

const bangkokDate = new Intl.DateTimeFormat('en-GB', {
  timeZone: 'Asia/Bangkok',
  day: '2-digit',
  month: '2-digit',
  year: 'numeric',
});

const bangkokTime = new Intl.DateTimeFormat('en-GB', {
  timeZone: 'Asia/Bangkok',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
});

@Component({
  selector: 'app-it05',
  standalone: true,
  templateUrl: './it05.html',
  styleUrls: ['./it05.scss', './it05-theme.scss'],
})
export class It05Component {
  readonly darkMode = signal(this.readDarkMode());
  readonly rightPanel = signal<QueuePanel>('ticket');
  readonly currentQueue = signal<It05QueueResponse | null>(null);
  readonly readingCurrent = signal(false);
  readonly saving = signal(false);
  readonly showingIssueProgress = signal(false);
  readonly actionError = signal('');
  readonly queueError = signal('');

  private readonly destroyRef = inject(DestroyRef);
  private readonly it05 = inject(It05Service);
  private currentRequest?: Subscription;

  constructor() {
    this.loadCurrentQueue();
  }

  toggleTheme() {
    const dark = !this.darkMode();
    this.darkMode.set(dark);
    try {
      localStorage.setItem(themeStorageKey, dark ? 'dark' : 'light');
    } catch {
      // The active page still switches themes if browser storage is blocked.
    }
  }

  getQueue() {
    if (this.saving()) return;

    this.actionError.set('');
    this.saving.set(true);
    const progressTimer = timer(200).subscribe(() => this.showingIssueProgress.set(true));
    this.it05.nextQueue().pipe(
      takeUntilDestroyed(this.destroyRef),
      finalize(() => {
        progressTimer.unsubscribe();
        this.showingIssueProgress.set(false);
        this.saving.set(false);
      }),
    ).subscribe({
      next: (ticket) => {
        this.cancelCurrentRequest();
        this.queueError.set('');
        this.currentQueue.set(ticket);
        this.rightPanel.set('ticket');
      },
      error: (response: HttpErrorResponse) => {
        const full = response.status === 400 && response.error?.error === 'queue reached Z9';
        this.actionError.set(full ? 'คิวถึง Z9 แล้ว กรุณาล้างคิวก่อนรับบัตรใหม่' : 'รับบัตรคิวไม่สำเร็จ');
      },
    });
  }

  clearQueue() {
    if (this.saving()) return;

    this.actionError.set('');
    this.saving.set(true);
    this.it05.clearQueue().pipe(
      takeUntilDestroyed(this.destroyRef),
      finalize(() => this.saving.set(false)),
    ).subscribe({
      next: (res) => {
        this.cancelCurrentRequest();
        this.queueError.set('');
        this.currentQueue.set(res);
        this.rightPanel.set('clear');
      },
      error: () => {
        this.actionError.set('ล้างคิวไม่สำเร็จ');
      },
    });
  }

  formatDate(timestamp: string) {
    return bangkokDate.format(new Date(timestamp));
  }

  formatTime(timestamp: string) {
    return bangkokTime.format(new Date(timestamp));
  }

  private readDarkMode() {
    try {
      return localStorage.getItem(themeStorageKey) === 'dark';
    } catch {
      return false;
    }
  }

  private loadCurrentQueue() {
    this.cancelCurrentRequest();
    this.queueError.set('');
    this.currentQueue.set(null);
    this.readingCurrent.set(true);
    this.currentRequest = this.it05.currentQueue().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: (res) => {
        this.currentQueue.set(res);
        this.readingCurrent.set(false);
      },
      error: () => {
        this.queueError.set('อ่านหมายเลขคิวปัจจุบันไม่สำเร็จ');
        this.readingCurrent.set(false);
      },
    });
  }

  private cancelCurrentRequest() {
    this.currentRequest?.unsubscribe();
    this.currentRequest = undefined;
    this.readingCurrent.set(false);
  }
}
