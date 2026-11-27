// The PIN screen: shown when the Q2 answers 401, gone once the PIN it shows is typed.

import { $ } from './dom.js';
import { login } from './api.js';

let done = null;

export function askPin() {
  return new Promise((resolve) => {
    $('app').inert = true;
    $('np').inert = true;
    $('pin').hidden = false;
    $('pinIn').value = '';
    $('pinError').hidden = true;
    $('pinGo').disabled = true;
    requestAnimationFrame(() => $('pinIn').focus());
    done = () => {
      $('pin').hidden = true;
      $('app').inert = false;
      $('np').inert = false;
      done = null;
      resolve();
    };
  });
}

export function initSignin() {
  const input = $('pinIn');
  input.addEventListener('input', () => {
    const digits = input.value.replace(/\D/g, '').slice(0, 6);
    if (digits !== input.value) input.value = digits;
    $('pinGo').disabled = digits.length !== 6;
    $('pinError').hidden = true;
    if (digits.length === 6) $('pinForm').requestSubmit();
  });
  $('pinForm').addEventListener('submit', async (event) => {
    event.preventDefault();
    const pin = input.value;
    if (pin.length !== 6 || $('pinGo').dataset.busy) return;
    $('pinGo').dataset.busy = '1';
    $('pinGo').disabled = true;
    $('pinGo').textContent = 'Signing In…';
    let problem = null;
    try {
      problem = await login(pin);
    } catch (error) {
      problem = error.message;
    }
    delete $('pinGo').dataset.busy;
    $('pinGo').textContent = 'Sign In';
    if (!problem) {
      done?.();
      return;
    }
    $('pinError').textContent = /sign in|wrong|pin/i.test(problem) ? "That PIN isn't right. Check the Q2's screen and try again." : problem;
    $('pinError').hidden = false;
    input.value = '';
    input.classList.remove('shake');
    void input.offsetWidth;
    input.classList.add('shake');
    input.focus();
  });
}
