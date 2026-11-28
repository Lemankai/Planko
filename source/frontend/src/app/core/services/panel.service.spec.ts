import { TestBed } from '@angular/core/testing';
import { provideZonelessChangeDetection } from '@angular/core';

import { PanelService } from './panel.service';

describe('PanelService', () => {
  let service: PanelService;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideZonelessChangeDetection()],
    });
    service = TestBed.inject(PanelService);
  });

  it('initial state: all slots closed', () => {
    expect(service.right().isOpen).toBeFalse();
    expect(service.left().isOpen).toBeFalse();
    expect(service.center().isOpen).toBeFalse();
    expect(service.anyOpen()).toBeFalse();
  });

  it('openRight sets right slot open with title and size', () => {
    service.openRight('Test', 'lg');
    expect(service.right().isOpen).toBeTrue();
    expect(service.right().title).toBe('Test');
    expect(service.right().size).toBe('lg');
    expect(service.anyOpen()).toBeTrue();
  });

  it('openLeft sets left slot open', () => {
    service.openLeft('Left Title', 'sm');
    expect(service.left().isOpen).toBeTrue();
    expect(service.left().title).toBe('Left Title');
    expect(service.left().size).toBe('sm');
  });

  it('openCenter sets center slot open', () => {
    service.openCenter('Center Title', 'xl');
    expect(service.center().isOpen).toBeTrue();
    expect(service.center().title).toBe('Center Title');
    expect(service.center().size).toBe('xl');
  });

  it('openNext routes to right first', () => {
    const slot = service.openNext('A');
    expect(slot).toBe('right');
    expect(service.right().isOpen).toBeTrue();
    expect(service.right().title).toBe('A');
  });

  it('openNext routes to left when right is open', () => {
    service.openRight('First');
    const slot = service.openNext('B');
    expect(slot).toBe('left');
    expect(service.left().isOpen).toBeTrue();
    expect(service.left().title).toBe('B');
  });

  it('openNext routes to center when right and left are open', () => {
    service.openRight('First');
    service.openLeft('Second');
    const slot = service.openNext('C');
    expect(slot).toBe('center');
    expect(service.center().isOpen).toBeTrue();
    expect(service.center().title).toBe('C');
  });

  it("close('right') closes all slots", () => {
    service.openRight('R');
    service.openLeft('L');
    service.openCenter('C');
    service.close('right');
    expect(service.right().isOpen).toBeFalse();
    expect(service.left().isOpen).toBeFalse();
    expect(service.center().isOpen).toBeFalse();
  });

  it("close('left') closes left and center but keeps right", () => {
    service.openRight('R');
    service.openLeft('L');
    service.openCenter('C');
    service.close('left');
    expect(service.right().isOpen).toBeTrue();
    expect(service.left().isOpen).toBeFalse();
    expect(service.center().isOpen).toBeFalse();
  });

  it("close('center') closes only center", () => {
    service.openRight('R');
    service.openLeft('L');
    service.openCenter('C');
    service.close('center');
    expect(service.right().isOpen).toBeTrue();
    expect(service.left().isOpen).toBeTrue();
    expect(service.center().isOpen).toBeFalse();
  });

  it('closeAll closes everything', () => {
    service.openRight('R');
    service.openLeft('L');
    service.openCenter('C');
    service.closeAll();
    expect(service.right().isOpen).toBeFalse();
    expect(service.left().isOpen).toBeFalse();
    expect(service.center().isOpen).toBeFalse();
    expect(service.anyOpen()).toBeFalse();
  });

  it('anyOpen reflects open state', () => {
    expect(service.anyOpen()).toBeFalse();
    service.openRight('Test');
    expect(service.anyOpen()).toBeTrue();
    service.closeAll();
    expect(service.anyOpen()).toBeFalse();
  });
});
