import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideZonelessChangeDetection } from '@angular/core';

import { SlidePanelComponent } from './slide-panel.component';

describe('SlidePanelComponent', () => {
  let component: SlidePanelComponent;
  let fixture: ComponentFixture<SlidePanelComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [SlidePanelComponent],
      providers: [provideZonelessChangeDetection()],
    }).compileComponents();

    fixture = TestBed.createComponent(SlidePanelComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  it('should have role=dialog attribute', () => {
    const panel = fixture.nativeElement.querySelector('.slide-panel');
    expect(panel.getAttribute('role')).toBe('dialog');
  });

  it('should set aria-modal=true when isOpen is true', async () => {
    fixture.componentRef.setInput('isOpen', true);
    fixture.detectChanges();
    await fixture.whenStable();
    const panel = fixture.nativeElement.querySelector('.slide-panel');
    expect(panel.getAttribute('aria-modal')).toBe('true');
  });

  it('should apply panel-open class when isOpen=true', async () => {
    fixture.componentRef.setInput('isOpen', true);
    fixture.detectChanges();
    await fixture.whenStable();
    const panel = fixture.nativeElement.querySelector('.slide-panel');
    expect(panel.classList).toContain('panel-open');
  });

  it('should apply panel-left class when side=left', async () => {
    fixture.componentRef.setInput('side', 'left');
    fixture.detectChanges();
    await fixture.whenStable();
    const panel = fixture.nativeElement.querySelector('.slide-panel');
    expect(panel.classList).toContain('panel-left');
  });

  it('should emit closed on close button click', () => {
    let emitted = false;
    component.closed.subscribe(() => { emitted = true; });
    const closeBtn = fixture.nativeElement.querySelector('.close-btn');
    closeBtn.click();
    expect(emitted).toBeTrue();
  });

  it('should set currentWidth to 400 when size=sm', async () => {
    fixture.componentRef.setInput('size', 'sm');
    fixture.detectChanges();
    await fixture.whenStable();
    expect(component.currentWidth()).toBe(400);
  });

  it('should set currentWidth to 750 when size=lg', async () => {
    fixture.componentRef.setInput('size', 'lg');
    fixture.detectChanges();
    await fixture.whenStable();
    expect(component.currentWidth()).toBe(750);
  });

  it('should render S/M/L preset buttons when not mobile', async () => {
    component.isMobile.set(false);
    fixture.detectChanges();
    await fixture.whenStable();
    const presetBtns = fixture.nativeElement.querySelectorAll('.preset-btn');
    expect(presetBtns.length).toBe(3);
  });

  it('should highlight active preset when size=md', async () => {
    component.isMobile.set(false);
    fixture.componentRef.setInput('size', 'md');
    fixture.detectChanges();
    await fixture.whenStable();
    const activeBtn = fixture.nativeElement.querySelector('.preset-active');
    expect(activeBtn).toBeTruthy();
    expect(activeBtn.textContent.trim()).toBe('M');
  });
});
